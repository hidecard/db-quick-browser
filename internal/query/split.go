package query

import (
	"strings"

	"dbquickbrowser/internal/model"
)

// SplitStatements carves a multi-statement SQL text into individual
// statements for the tab runner. Semicolons inside string literals,
// quoted identifiers and comments do not split. Dialect rules:
//
//   - ” doubling escapes a quote in every dialect; E'...' strings use
//     backslash escapes (PostgreSQL, harmless elsewhere).
//   - MySQL: backslash escapes inside '...' and "..." strings, and #
//     line comments. A -- comment needs whitespace after the dashes
//     (MySQL rule), so SELECT 1--1 stays one expression.
//   - PostgreSQL: dollar-quoted strings $tag$...$tag$ and nested
//     /* /* */ */ block comments.
//   - "...", `...` and [...] are quoted identifiers (doubling escapes
//     the closing quote where the dialect supports it).
//
// An empty dialect name means "generic": dollar-quoting on, backslash
// escapes off (used before a session exists). Unterminated strings or
// comments run to the end of input — the database reports the syntax
// error, the splitter never invents a boundary. Comment-only and empty
// segments are dropped. Offsets are rune offsets; SQL is the trimmed
// statement without its terminating semicolon.
func SplitStatements(dialectName, sqlText string) []model.StatementSpan {
	r := []rune(sqlText)
	mysql := dialectName == "mysql"
	postgres := dialectName == "postgres" || dialectName == ""

	spans := []model.StatementSpan{}
	segStart := 0 // rune index where the current segment began
	hasCode := false

	flush := func(end int) {
		if !hasCode {
			return
		}
		start, stop := segStart, end
		for start < stop && isSpaceRune(r[start]) {
			start++
		}
		for stop > start && isSpaceRune(r[stop-1]) {
			stop--
		}
		if start < stop {
			spans = append(spans, model.StatementSpan{
				SQL: string(r[start:stop]), Start: start, End: stop,
			})
		}
	}

	i := 0
	for i < len(r) {
		c := r[i]
		switch {
		case c == ';':
			flush(i)
			i++
			segStart = i
			hasCode = false
		case c == '-' && i+1 < len(r) && r[i+1] == '-' &&
			(!mysql || i+2 >= len(r) || isSpaceRune(r[i+2])):
			// Line comment: to (not including) the newline.
			for i < len(r) && r[i] != '\n' {
				i++
			}
		case mysql && c == '#':
			for i < len(r) && r[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(r) && r[i+1] == '*':
			i = skipBlockComment(r, i, postgres)
		case c == '\'' || (mysql && c == '"'):
			hasCode = true
			// E'...' prefix: the E was consumed as a code rune in the
			// previous step; backslash escapes apply.
			escape := mysql || (i > 0 && (r[i-1] == 'E' || r[i-1] == 'e') &&
				(i < 2 || !isIdentRune(r[i-2])))
			i = skipQuoted(r, i, c, escape)
		case c == '"' || c == '`':
			hasCode = true
			i = skipQuoted(r, i, c, false)
		case c == '[':
			hasCode = true
			i++
			// T-SQL bracket identifier; ]] is an escaped ], so
			// [a]];b] is one identifier, not a statement boundary.
			for i < len(r) {
				if r[i] == ']' {
					if i+1 < len(r) && r[i+1] == ']' {
						i += 2
						continue
					}
					i++ // closing ]
					break
				}
				i++
			}
		case postgres && c == '$':
			if tag, ok := dollarTagRunes(r[i:]); ok {
				hasCode = true
				i += len(tag)
				// Find the closing tag.
				for i < len(r) && !hasRunePrefix(r[i:], tag) {
					i++
				}
				if i < len(r) {
					i += len(tag)
				}
			} else {
				hasCode = true
				i++
			}
		default:
			if !isSpaceRune(c) {
				hasCode = true
			}
			i++
		}
	}
	flush(len(r))
	return spans
}

func isSpaceRune(c rune) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v'
}

func isIdentRune(c rune) bool {
	return c == '_' || c == '$' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') || c >= 0x80
}

// skipQuoted returns the index just past the closing quote of the
// quoted run starting at r[i] (the opening quote). Doubled quotes are
// escapes; with escape=true a backslash escapes the next rune.
func skipQuoted(r []rune, i int, quote rune, escape bool) int {
	i++ // opening quote
	for i < len(r) {
		switch {
		case escape && r[i] == '\\':
			i += 2
		case r[i] == quote:
			if i+1 < len(r) && r[i+1] == quote {
				i += 2
				continue
			}
			return i + 1
		default:
			i++
		}
	}
	return len(r)
}

// skipBlockComment returns the index just past */. PostgreSQL block
// comments nest; other dialects end at the first */.
func skipBlockComment(r []rune, i int, nest bool) int {
	depth := 0
	for i < len(r) {
		switch {
		case r[i] == '/' && i+1 < len(r) && r[i+1] == '*':
			depth++
			i += 2
			if !nest {
				// Still scan for the first closer below.
			}
		case r[i] == '*' && i+1 < len(r) && r[i+1] == '/':
			depth--
			i += 2
			if depth <= 0 || !nest {
				return i
			}
		default:
			i++
		}
	}
	return len(r)
}

// dollarTagRunes returns the $tag$ opener at the start of r, if any.
// The tag follows identifier rules without '$' and may not start with a
// digit, so $1 placeholders never match.
func dollarTagRunes(r []rune) ([]rune, bool) {
	if len(r) < 2 || r[0] != '$' {
		return nil, false
	}
	i := 1
	for i < len(r) && (isIdentRune(r[i]) && r[i] != '$') {
		if i == 1 && r[i] >= '0' && r[i] <= '9' {
			return nil, false
		}
		i++
	}
	if i < len(r) && r[i] == '$' {
		return r[:i+1], true
	}
	return nil, false
}

func hasRunePrefix(r, prefix []rune) bool {
	if len(r) < len(prefix) {
		return false
	}
	for i, c := range prefix {
		if r[i] != c {
			return false
		}
	}
	return true
}

// SplitSQLText is a convenience for callers that only need the
// statement texts.
func SplitSQLText(dialectName, sqlText string) []string {
	spans := SplitStatements(dialectName, sqlText)
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = strings.TrimSpace(s.SQL)
	}
	return out
}
