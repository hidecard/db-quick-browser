package aiassist

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func testSchema() string {
	return SchemaSummary([]model.ERDTable{
		{
			Name: "users", Type: "table",
			Columns: []model.ColumnInfo{
				{Name: "id", Type: "integer", PK: true, NotNull: true},
				{Name: "email", Type: "text", NotNull: true},
				{Name: "name", Type: "text"},
			},
		},
		{
			Name: "orders", Type: "table",
			Columns: []model.ColumnInfo{
				{Name: "id", Type: "integer", PK: true},
				{Name: "user_id", Type: "integer"},
				{Name: "total", Type: "numeric(10,2)"},
			},
			ForeignKeys: []model.FKInfo{
				{FromColumn: "user_id", ToTable: "users", ToColumn: "id"},
			},
		},
	})
}

func TestSchemaSummaryMetadataOnly(t *testing.T) {
	summary := testSchema()
	for _, want := range []string{
		"table users (", "id integer PRIMARY KEY", "email text NOT NULL",
		"table orders (", "FOREIGN KEY (user_id) REFERENCES users(id)",
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
}

func TestAskFencedParseAndRequestShape(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			gotBody, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Here you go:\n\n`+"```sql"+`\nSELECT email FROM users ORDER BY name;\n`+"```"+`\n\nThis lists every user's email sorted by name."}}]}`)
		}))
	defer server.Close()

	client := &Client{}
	resp, err := client.Ask(context.Background(), Config{
		BaseURL: server.URL + "/v1/", Model: "test-model", APIKey: "sk-test-123",
	}, "postgres", testSchema(), "list user emails sorted by name")
	if err != nil {
		t.Fatal(err)
	}
	if resp.SQL != "SELECT email FROM users ORDER BY name;" {
		t.Fatalf("sql = %q", resp.SQL)
	}
	if !strings.Contains(resp.Explanation, "lists every user's email") ||
		!strings.Contains(resp.Explanation, "Here you go") {
		t.Fatalf("explanation = %q", resp.Explanation)
	}
	if resp.Model != "test-model" {
		t.Fatalf("model = %q", resp.Model)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer sk-test-123" {
		t.Fatalf("path=%q auth=%q", gotPath, gotAuth)
	}
	// Request body: model, temperature, schema + question present.
	var payload struct {
		Model       string  `json:"model"`
		Temperature float64 `json:"temperature"`
		Messages    []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(gotBody, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Model != "test-model" || payload.Temperature != 0.1 ||
		len(payload.Messages) != 2 {
		t.Fatalf("payload = %+v", payload)
	}
	system := payload.Messages[0].Content
	if !strings.Contains(system, "table users") ||
		!strings.Contains(system, "postgres") {
		t.Fatalf("system prompt missing schema/dialect:\n%s", system)
	}
	if payload.Messages[1].Content != "list user emails sorted by name" {
		t.Fatalf("user message = %q", payload.Messages[1].Content)
	}
	if strings.Contains(string(gotBody), "sk-test-123") {
		t.Fatal("API key leaked into request body")
	}
}

func TestAskUnfencedAndNoKey(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			io.WriteString(w, `{"choices":[{"message":{"content":"SELECT COUNT(*) FROM orders"}}]}`)
		}))
	defer server.Close()

	resp, err := (&Client{}).Ask(context.Background(), Config{
		BaseURL: server.URL, Model: "llama3.1", // no key: local Ollama
	}, "sqlite", testSchema(), "how many orders?")
	if err != nil {
		t.Fatal(err)
	}
	if resp.SQL != "SELECT COUNT(*) FROM orders" || resp.Explanation != "" {
		t.Fatalf("resp = %+v", resp)
	}
	if gotAuth != "" {
		t.Fatalf("auth header sent without key: %q", gotAuth)
	}
}

func TestAskErrorMapping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"error":{"message":"Incorrect API key provided: sk-secret-999"}}`)
		}))
	defer server.Close()

	_, err := (&Client{}).Ask(context.Background(), Config{
		BaseURL: server.URL, Model: "gpt-4o-mini", APIKey: "sk-secret-999",
	}, "mysql", testSchema(), "hi")
	if err == nil {
		t.Fatal("401 accepted")
	}
	ae, ok := err.(*model.AppError)
	if !ok || ae.Code != "ai_provider_error" || ae.Retryable {
		t.Fatalf("err = %#v", err)
	}
	if !strings.Contains(ae.Detail, "HTTP 401") ||
		!strings.Contains(ae.Detail, "Incorrect API key") {
		t.Fatalf("detail = %q", ae.Detail)
	}
	if strings.Contains(err.Error(), "sk-secret-999") {
		t.Fatalf("key leaked in error: %v", err)
	}
}

func TestAskValidation(t *testing.T) {
	client := &Client{}
	ctx := context.Background()
	cases := []struct {
		cfg      Config
		question string
		want     string
	}{
		{Config{BaseURL: "ftp://example.com", Model: "m"}, "q", "http"},
		{Config{BaseURL: "not a url", Model: "m"}, "q", "http"},
		{Config{BaseURL: "https://user:pass@example.com/v1", Model: "m"}, "q", "credentials"},
		{Config{BaseURL: "https://api.openai.com/v1"}, "q", "model is not set"},
		{Config{BaseURL: "https://api.openai.com/v1", Model: "m"}, "  ", "Ask a question"},
		{Config{BaseURL: "https://api.openai.com/v1", Model: "m"},
			strings.Repeat("x", maxQuestionLen+1), "too long"},
	}
	for _, tc := range cases {
		_, err := client.Ask(ctx, tc.cfg, "sqlite", testSchema(), tc.question)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("cfg=%+v err=%v, want containing %q", tc.cfg, err, tc.want)
		}
	}
	if got, err := ValidateBaseURL(" http://localhost:11434/v1/ "); err != nil ||
		got != "http://localhost:11434/v1" {
		t.Fatalf("ValidateBaseURL = %q err=%v", got, err)
	}
}

func TestParseAnswer(t *testing.T) {
	sqlText, explanation := ParseAnswer(
		"```sql\nSELECT 1;\n```\nBecause reasons.")
	if sqlText != "SELECT 1;" || explanation != "Because reasons." {
		t.Fatalf("fenced = %q / %q", sqlText, explanation)
	}
	sqlText, explanation = ParseAnswer("```\nSELECT 2\n```")
	if sqlText != "SELECT 2" || explanation != "" {
		t.Fatalf("plain fence = %q / %q", sqlText, explanation)
	}
	sqlText, explanation = ParseAnswer("  SELECT 3  ")
	if sqlText != "SELECT 3" || explanation != "" {
		t.Fatalf("unfenced = %q / %q", sqlText, explanation)
	}
	// A non-sql fence is not mistaken for the answer.
	sqlText, _ = ParseAnswer("```python\nprint(1)\n```\n```sql\nSELECT 4\n```")
	if sqlText != "SELECT 4" {
		t.Fatalf("mixed fences sql = %q", sqlText)
	}
}
