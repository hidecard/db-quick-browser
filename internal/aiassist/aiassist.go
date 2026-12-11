// Package aiassist is the OpenAI-compatible AI assistant client: it
// sends a schema summary (table/column names, types, PK/FK only —
// never row data) plus the user's question to
// {baseURL}/chat/completions and parses back one SQL statement and a
// brief explanation. It works with OpenAI, OpenRouter, Ollama,
// LM Studio and anything else speaking the same API; the API key may
// be empty for local servers. The key is only ever sent in the
// Authorization header and is scrubbed from every error.
package aiassist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
)

// DefaultBaseURL is used before the user saves AI settings.
const DefaultBaseURL = "https://api.openai.com/v1"

// SecretRef is the fixed secrets-store reference for the API key.
const SecretRef = "ai-assistant"

const (
	requestTimeout  = 60 * time.Second
	maxQuestionLen  = 4000
	maxSchemaChars  = 60000
	maxResponseBody = 2 << 20 // 2 MB
)

// Config is one provider configuration. APIKey may be empty (local
// Ollama/LM Studio).
type Config struct {
	BaseURL string
	Model   string
	APIKey  string
}

// ValidateBaseURL checks an http/https base URL and returns it
// normalised (trimmed, no trailing slash). Empty is invalid here;
// callers substitute DefaultBaseURL for the unset case.
func ValidateBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", model.NewError("invalid_ai_settings",
			"AI base URL is required (e.g. https://api.openai.com/v1 or http://localhost:11434/v1)",
			"", false)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", model.NewError("invalid_ai_settings",
			"AI base URL must be an http:// or https:// URL: "+trimmed,
			"", false)
	}
	if parsed.User != nil {
		return "", model.NewError("invalid_ai_settings",
			"AI base URL must not contain credentials — put the API key in the API key field",
			"", false)
	}
	return strings.TrimRight(trimmed, "/"), nil
}

// SchemaSummary renders table metadata as compact DDL-ish text for
// the prompt: table name, each column's name/type/PK marker, and FK
// mappings. It takes only metadata structs, so row data cannot leak
// into the prompt by construction. Output is capped; truncation is
// noted in the text.
func SchemaSummary(tables []model.ERDTable) string {
	var b strings.Builder
	for _, table := range tables {
		if b.Len() > maxSchemaChars {
			fmt.Fprintf(&b, "\n-- (schema truncated: %d tables total)\n",
				len(tables))
			break
		}
		kind := "table"
		if table.Type == "view" {
			kind = "view"
		}
		fmt.Fprintf(&b, "%s %s (\n", kind, table.Name)
		for _, col := range table.Columns {
			line := "  " + col.Name
			if col.Type != "" {
				line += " " + col.Type
			}
			if col.PK {
				line += " PRIMARY KEY"
			}
			if col.NotNull {
				line += " NOT NULL"
			}
			b.WriteString(line + ",\n")
		}
		for _, fk := range table.ForeignKeys {
			fmt.Fprintf(&b, "  FOREIGN KEY (%s) REFERENCES %s(%s),\n",
				fk.FromColumn, fk.ToTable, fk.ToColumn)
		}
		b.WriteString(")\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// Client calls the chat-completions endpoint. The zero value is
// ready to use; HTTP is injectable for tests.
type Client struct {
	HTTP *http.Client
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

// Ask sends schemaSummary + question for the given dialect and parses
// the reply into SQL + explanation. The SQL is returned, never run.
func (c *Client) Ask(ctx context.Context, cfg Config,
	dialect, schemaSummary, question string) (model.AIResponse, error) {
	baseURL, err := ValidateBaseURL(cfg.BaseURL)
	if err != nil {
		return model.AIResponse{}, err
	}
	modelName := strings.TrimSpace(cfg.Model)
	if modelName == "" {
		return model.AIResponse{}, model.NewError("invalid_ai_settings",
			"AI model is not set — enter a model name in AI settings (e.g. gpt-4o-mini, or your local Ollama model)",
			"", false)
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return model.AIResponse{}, model.NewError("invalid_ai_request",
			"Ask a question first", "", false)
	}
	if len(question) > maxQuestionLen {
		return model.AIResponse{}, model.NewError("invalid_ai_request",
			fmt.Sprintf("Question is too long (max %d characters)", maxQuestionLen),
			"", false)
	}

	system := fmt.Sprintf(`You are a SQL assistant inside a database browser app.
The database dialect is %s. Answer with exactly one SQL statement for that dialect, in a `+"```sql"+` fenced code block, followed by a brief explanation (2-3 sentences) of what it does.
Rules:
- Use only the tables and columns in the schema below.
- One statement only; no multiple statements.
- Prefer SELECT unless the user clearly asks to change data.
- Never invent tables, columns or values that are not in the schema or question.

Schema:
%s`, dialect, schemaSummary)

	payload, err := json.Marshal(chatRequest{
		Model: modelName,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: question},
		},
		Temperature: 0.1,
	})
	if err != nil {
		return model.AIResponse{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return model.AIResponse{}, scrubKey(
			model.NewError("invalid_ai_settings",
				"AI base URL is not usable", err.Error(), false), cfg.APIKey)
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return model.AIResponse{}, scrubKey(model.NewError(
			"ai_unreachable",
			"Could not reach the AI provider — check the base URL and your connection",
			err.Error(), true), cfg.APIKey)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return model.AIResponse{}, scrubKey(model.NewError(
			"ai_unreachable", "Reading the AI provider response failed",
			err.Error(), true), cfg.APIKey)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.AIResponse{}, scrubKey(providerError(
			resp.StatusCode, body), cfg.APIKey)
	}
	content, err := parseChatContent(body)
	if err != nil {
		return model.AIResponse{}, scrubKey(err, cfg.APIKey)
	}
	sqlText, explanation := ParseAnswer(content)
	if sqlText == "" {
		return model.AIResponse{}, model.NewError("ai_empty_response",
			"The AI provider returned an empty answer — try rephrasing the question",
			"", true)
	}
	return model.AIResponse{
		SQL: sqlText, Explanation: explanation, Model: modelName,
	}, nil
}

// providerError maps a non-2xx response to an AppError carrying the
// HTTP status and the provider's own message when it sent one.
func providerError(status int, body []byte) error {
	message := ""
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		message = strings.TrimSpace(parsed.Error.Message)
	}
	if message == "" {
		message = strings.TrimSpace(string(body))
		if len(message) > 500 {
			message = message[:500] + "…"
		}
	}
	detail := fmt.Sprintf("HTTP %d", status)
	if message != "" {
		detail += ": " + message
	}
	retryable := status == http.StatusTooManyRequests || status >= 500
	return model.NewError("ai_provider_error",
		"AI provider request failed", detail, retryable)
}

// parseChatContent extracts choices[0].message.content, accepting
// both the string form and the content-parts array form some
// OpenAI-compatible servers return.
func parseChatContent(body []byte) (string, error) {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", model.NewError("ai_bad_response",
			"The AI provider returned an unreadable response",
			err.Error(), true)
	}
	if len(parsed.Choices) == 0 {
		return "", model.NewError("ai_bad_response",
			"The AI provider returned no choices", "", true)
	}
	raw := parsed.Choices[0].Message.Content
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text, nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, part := range parts {
			b.WriteString(part.Text)
		}
		return b.String(), nil
	}
	return "", model.NewError("ai_bad_response",
		"The AI provider returned an unreadable message content", "", true)
}

// ParseAnswer splits an assistant reply into SQL and explanation: the
// first ```sql (or plain ```) fenced block is the SQL and everything
// outside it is the explanation. Without a fence, the whole trimmed
// reply is treated as SQL with no explanation.
func ParseAnswer(content string) (sqlText, explanation string) {
	lines := strings.Split(content, "\n")
	start, end := -1, -1
	inOtherFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if start < 0 {
			if strings.HasPrefix(trimmed, "```") {
				if inOtherFence {
					inOtherFence = false
					continue
				}
				lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				if lang == "" || strings.EqualFold(lang, "sql") {
					start = i
				} else {
					inOtherFence = true
				}
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			end = i
			break
		}
	}
	if start < 0 {
		return strings.TrimSpace(content), ""
	}
	if end < 0 {
		end = len(lines) // unterminated fence: take the rest
	}
	sqlText = strings.TrimSpace(strings.Join(lines[start+1:end], "\n"))
	var outside []string
	outside = append(outside, lines[:start]...)
	if end < len(lines) {
		outside = append(outside, lines[end+1:]...)
	}
	explanation = strings.TrimSpace(strings.Join(outside, "\n"))
	return sqlText, explanation
}

// scrubKey removes the API key from an error's text, in case a
// provider or transport error echoed it back.
func scrubKey(err error, key string) error {
	if err == nil || key == "" {
		return err
	}
	if ae, ok := err.(*model.AppError); ok {
		ae.Message = strings.ReplaceAll(ae.Message, key, "***")
		ae.Detail = strings.ReplaceAll(ae.Detail, key, "***")
		return ae
	}
	return model.NewError("ai_error",
		strings.ReplaceAll(err.Error(), key, "***"), "", false)
}
