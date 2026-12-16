package drivers

import (
	"fmt"
	"strings"

	"dbquickbrowser/internal/model"
)

// AnalyzeStatement is the safety-guard analysis behind ClassifyQuery:
// statement kind, whether a top-level WHERE is present, the target table
// for destructive statements, and what confirmation the UI must collect.
//
// It is a heuristic tokenizer, not a SQL parser. It understands -- and
// /* */ comments, single-quoted strings (” doubling, E'...' backslash
// escapes, PostgreSQL dollar-quoting), and quoted identifiers ("...",
// `...`, [...]), and tracks parenthesis depth so a WHERE inside a
// subquery or CTE does not count as the statement's WHERE. Known limits:
// MySQL backslash escapes inside plain strings are not honoured (a string
// ending in \' could confuse it), and exotic syntax (multi-table DELETE,
// UPDATE ... FROM joins naming several tables) only yields the first
// target table. When in doubt it errs toward requiring confirmation:
// an UPDATE/DELETE whose WHERE it cannot see at depth 0 is flagged.
func AnalyzeStatement(sqlText string) model.ClassifyResult {
	tokens := tokenize(sqlText)
	result := model.ClassifyResult{Kind: string(Classify(sqlText))}

	for _, tok := range tokens {
		if tok.kind == tokWord && tok.depth == 0 && strings.EqualFold(tok.text, "where") {
			result.HasWhere = true
			break
		}
	}

	first := ""
	if len(tokens) > 0 && tokens[0].kind == tokWord {
		first = strings.ToUpper(tokens[0].text)
	}
	result.TargetTable = targetTable(tokens, first)

	switch {
	case first == "DROP" || first == "TRUNCATE" || first == "ALTER":
		result.NeedsConfirm = "type-name"
		verb := first
		if result.TargetTable != "" {
			result.Message = fmt.Sprintf(
				"%s permanently changes or removes table %q and its data. Type the table name to confirm.",
				verb, result.TargetTable)
		} else {
			result.Message = fmt.Sprintf(
				"%s is destructive and cannot be undone. Confirm to continue.", verb)
		}
	case (result.Kind == string(KindUpdate) || result.Kind == string(KindDelete)) && !result.HasWhere:
		result.NeedsConfirm = "where"
		verb := strings.ToUpper(result.Kind)
		if result.TargetTable != "" {
			result.Message = fmt.Sprintf(
				"%s without a WHERE clause will affect every row in %q.", verb, result.TargetTable)
		} else {
			result.Message = fmt.Sprintf(
				"%s without a WHERE clause will affect every row in the table.", verb)
		}
	}
	return result
}

// targetTable extracts the table named by UPDATE / DELETE FROM /
// INSERT INTO / CREATE TABLE / DROP TABLE / TRUNCATE / ALTER TABLE, stripping quoting and any schema
// prefix. Returns "" when the shape is not recognised.
func targetTable(tokens []token, first string) string {
	wordAt := func(i int) string {
		if i < len(tokens) && tokens[i].kind == tokWord {
			return strings.ToUpper(tokens[i].text)
		}
		return ""
	}
	// identAt reads [schema.]table at token i and returns the table part.
	identAt := func(i int) string {
		name, next := identToken(tokens, i)
		if name == "" {
			return ""
		}
		if next < len(tokens) && tokens[next].kind == tokPunct && tokens[next].text == "." {
			if table, _ := identToken(tokens, next+1); table != "" {
				return table
			}
		}
		return name
	}
	skip := func(i int, words ...string) int {
		for _, w := range words {
			if wordAt(i) == w {
				i++
			}
		}
		return i
	}

	switch first {
	case "UPDATE":
		i := 1
		// SQLite: UPDATE OR IGNORE/REPLACE/... ; MySQL: UPDATE IGNORE.
		if wordAt(i) == "OR" {
			i += 2
		} else {
			i = skip(i, "IGNORE")
		}
		i = skip(i, "ONLY")
		return identAt(i)
	case "DELETE":
		i := skip(1, "FROM")
		if i == 1 {
			return "" // multi-table DELETE syntax; do not guess
		}
		i = skip(i, "ONLY")
		return identAt(i)
	case "DROP":
		if wordAt(1) != "TABLE" {
			return ""
		}
		i := 2
		if wordAt(i) == "IF" && wordAt(i+1) == "EXISTS" {
			i += 2
		}
		return identAt(i)
	case "TRUNCATE":
		i := skip(1, "TABLE")
		i = skip(i, "ONLY")
		return identAt(i)
	case "INSERT", "REPLACE":
		// Audit-log target (Studio Phase 3); confirmation logic does
		// not use INSERT targets.
		i := skip(1, "INTO")
		i = skip(i, "ONLY")
		return identAt(i)
	case "CREATE":
		i := skip(1, "TEMP", "TEMPORARY", "UNLOGGED")
		if wordAt(i) != "TABLE" {
			return ""
		}
		i++
		if wordAt(i) == "IF" && wordAt(i+1) == "NOT" && wordAt(i+2) == "EXISTS" {
			i += 3
		}
		return identAt(i)
	case "ALTER":
		if wordAt(1) != "TABLE" {
			return ""
		}
		i := 2
		if wordAt(i) == "IF" && wordAt(i+1) == "EXISTS" {
			i += 2
		}
		i = skip(i, "ONLY")
		return identAt(i)
	}
	return ""
}

// identToken returns the identifier text at token i (bare word or quoted
// identifier, unescaped) and the index after it.
func identToken(tokens []token, i int) (string, int) {
	if i >= len(tokens) {
		return "", i
	}
	tok := tokens[i]
	switch tok.kind {
	case tokWord:
		// Keywords that cannot be a bare table name here.
		switch strings.ToUpper(tok.text) {
		case "SET", "WHERE", "VALUES", "SELECT", "FROM", "USING", "RETURNING":
			return "", i
		}
		return tok.text, i + 1
	case tokIdent:
		return tok.text, i + 1
	}
	return "", i
}

type tokenKind int

const (
	tokWord  tokenKind = iota
	tokIdent           // quoted identifier, text already unescaped
	tokString
	tokPunct
)

type token struct {
	kind  tokenKind
	text  string
	depth int // parenthesis depth at this token
}

// tokenize splits SQL into words, quoted identifiers, string literals and
// punctuation, dropping comments and whitespace. String contents are kept
// as opaque tokString so keywords inside them never match.
func tokenize(s string) []token {
	var tokens []token
	depth := 0
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f':
			i++
		case c == '-' && i+1 < len(s) && s[i+1] == '-':
			// Line comment (MySQL requires whitespace after --, but
			// treating a--b as a comment only errs toward confirming).
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				i = len(s)
			} else {
				i += 2 + end + 2
			}
		case c == '#':
			// MySQL line comment.
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '\'' || ((c == 'E' || c == 'e') && i+1 < len(s) && s[i+1] == '\''):
			escape := c != '\''
			if escape {
				i++ // consume the E prefix
			}
			i++ // opening quote
			for i < len(s) {
				if escape && s[i] == '\\' {
					i += 2
					continue
				}
				if s[i] == '\'' {
					if i+1 < len(s) && s[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			tokens = append(tokens, token{kind: tokString, depth: depth})
		case c == '$':
			// PostgreSQL dollar-quoted string $tag$...$tag$ (but $1 is a
			// placeholder, not a quote).
			if tag, ok := dollarTag(s[i:]); ok {
				rest := s[i+len(tag):]
				if end := strings.Index(rest, tag); end >= 0 {
					i += len(tag) + end + len(tag)
				} else {
					i = len(s)
				}
				tokens = append(tokens, token{kind: tokString, depth: depth})
			} else {
				i++
				for i < len(s) && s[i] >= '0' && s[i] <= '9' {
					i++
				}
				tokens = append(tokens, token{kind: tokPunct, text: "$", depth: depth})
			}
		case c == '"' || c == '`' || c == '[':
			close := c
			if c == '[' {
				close = ']'
			}
			i++
			var name strings.Builder
			for i < len(s) {
				if s[i] == close {
					if close != ']' && i+1 < len(s) && s[i+1] == close {
						name.WriteByte(close)
						i += 2
						continue
					}
					i++
					break
				}
				name.WriteByte(s[i])
				i++
			}
			tokens = append(tokens, token{kind: tokIdent, text: name.String(), depth: depth})
		case c == '(':
			tokens = append(tokens, token{kind: tokPunct, text: "(", depth: depth})
			depth++
			i++
		case c == ')':
			if depth > 0 {
				depth--
			}
			tokens = append(tokens, token{kind: tokPunct, text: ")", depth: depth})
			i++
		case isWordStart(c):
			start := i
			for i < len(s) && isWordChar(s[i]) {
				i++
			}
			tokens = append(tokens, token{kind: tokWord, text: s[start:i], depth: depth})
		default:
			tokens = append(tokens, token{kind: tokPunct, text: string(c), depth: depth})
			i++
		}
	}
	return tokens
}

func isWordStart(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c >= 0x80
}

func isWordChar(c byte) bool {
	return isWordStart(c) || (c >= '0' && c <= '9') || c == '$'
}

// dollarTag returns the opening $tag$ of a dollar-quoted string, if s
// starts with one. The tag follows identifier rules without '$' or digits
// first, so $1 placeholders do not match.
func dollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	i := 1
	for i < len(s) && (isWordStart(s[i]) || (s[i] >= '0' && s[i] <= '9' && i > 1)) {
		i++
	}
	if i < len(s) && s[i] == '$' {
		return s[:i+1], true
	}
	return "", false
}
