package phase9

import (
	"strings"

	"dbquickbrowser/internal/model"
)

// SQL formatter + linter (Phase 9). Both work on a small tokenizer
// that preserves string literals, quoted identifiers and comments
// verbatim; keyword casing and layout are heuristics, not a full
// parser, so unusual SQL still round-trips token-for-token.

type tokKind int

const (
	tokWord tokKind = iota
	tokString
	tokQuotedIdent
	tokComment
	tokNumber
	tokSymbol
)

type token struct {
	kind tokKind
	text string
	pos  int // rune offset in the source
}

func tokenizeSQL(sql string) []token {
	runes := []rune(sql)
	var toks []token
	i := 0
	for i < len(runes) {
		c := runes[i]
		start := i
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '-' && i+1 < len(runes) && runes[i+1] == '-':
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
			toks = append(toks, token{tokComment, string(runes[start:i]), start})
		case c == '/' && i+1 < len(runes) && runes[i+1] == '*':
			i += 2
			for i+1 < len(runes) && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			i = min(i+2, len(runes))
			toks = append(toks, token{tokComment, string(runes[start:i]), start})
		case c == '\'':
			i++
			for i < len(runes) {
				if runes[i] == '\'' {
					if i+1 < len(runes) && runes[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			toks = append(toks, token{tokString, string(runes[start:i]), start})
		case c == '"' || c == '`':
			i++
			for i < len(runes) && runes[i] != c {
				i++
			}
			i = min(i+1, len(runes))
			toks = append(toks, token{tokQuotedIdent, string(runes[start:i]), start})
		case c == '[':
			for i < len(runes) && runes[i] != ']' {
				i++
			}
			i = min(i+1, len(runes))
			toks = append(toks, token{tokQuotedIdent, string(runes[start:i]), start})
		case isWordStart(c):
			for i < len(runes) && isWordChar(runes[i]) {
				i++
			}
			toks = append(toks, token{tokWord, string(runes[start:i]), start})
		case c >= '0' && c <= '9':
			for i < len(runes) && (isWordChar(runes[i]) || runes[i] == '.') {
				i++
			}
			toks = append(toks, token{tokNumber, string(runes[start:i]), start})
		case c == '$' && i+1 < len(runes) && runes[i+1] >= '0' && runes[i+1] <= '9':
			i++
			for i < len(runes) && runes[i] >= '0' && runes[i] <= '9' {
				i++
			}
			toks = append(toks, token{tokSymbol, string(runes[start:i]), start})
		default:
			// Multi-character operators first.
			if i+1 < len(runes) {
				two := string(runes[i : i+2])
				switch two {
				case ">=", "<=", "<>", "!=", "||", "::", ":=", "->", "=>":
					toks = append(toks, token{tokSymbol, two, start})
					i += 2
					continue
				}
				if two == "->" && i+2 < len(runes) && runes[i+2] == '>' {
					toks = append(toks, token{tokSymbol, "->>", start})
					i += 3
					continue
				}
			}
			toks = append(toks, token{tokSymbol, string(c), start})
			i++
		}
	}
	return toks
}

func isWordStart(c rune) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c > 127
}

func isWordChar(c rune) bool {
	return isWordStart(c) || (c >= '0' && c <= '9') || c == '$'
}

var sqlKeywords = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "AND": true, "OR": true,
	"NOT": true, "NULL": true, "IS": true, "IN": true, "LIKE": true,
	"ILIKE": true, "BETWEEN": true, "EXISTS": true, "CASE": true,
	"WHEN": true, "THEN": true, "ELSE": true, "END": true, "AS": true,
	"ON": true, "USING": true, "JOIN": true, "LEFT": true, "RIGHT": true,
	"INNER": true, "OUTER": true, "FULL": true, "CROSS": true,
	"NATURAL": true, "GROUP": true, "ORDER": true, "BY": true,
	"HAVING": true, "LIMIT": true, "OFFSET": true, "UNION": true,
	"INTERSECT": true, "EXCEPT": true, "ALL": true, "DISTINCT": true,
	"INSERT": true, "INTO": true, "VALUES": true, "UPDATE": true,
	"SET": true, "DELETE": true, "CREATE": true, "TABLE": true,
	"DROP": true, "ALTER": true, "INDEX": true, "PRIMARY": true,
	"KEY": true, "FOREIGN": true, "REFERENCES": true, "UNIQUE": true,
	"CHECK": true, "DEFAULT": true, "CONSTRAINT": true, "RETURNING": true,
	"WITH": true, "RECURSIVE": true, "ASC": true, "DESC": true,
	"NULLS": true, "FIRST": true, "LAST": true, "TRUE": true,
	"FALSE": true, "CAST": true, "COALESCE": true, "COUNT": true,
	"SUM": true, "AVG": true, "MIN": true, "MAX": true, "OVER": true,
	"PARTITION": true, "ROW_NUMBER": true, "RANK": true, "FETCH": true,
	"ONLY": true, "TOP": true, "IF": true, "TEMPORARY": true,
	"TEMP": true, "VIEW": true, "TRUNCATE": true, "BEGIN": true,
	"COMMIT": true, "ROLLBACK": true, "TRANSACTION": true,
	"CONFLICT": true, "DO": true, "NOTHING": true, "EXCLUDED": true,
	"VACUUM": true, "ANALYZE": true, "EXPLAIN": true, "PRAGMA": true,
	"SHOW": true, "DESCRIBE": true, "ADD": true, "COLUMN": true,
	"RENAME": true, "TO": true, "CASCADE": true, "RESTRICT": true,
	"ACTION": true, "GENERATED": true, "ALWAYS": true, "IDENTITY": true,
	"STORED": true, "VIRTUAL": true, "AUTOINCREMENT": true,
	"AUTO_INCREMENT": true, "UNSIGNED": true, "ZEROFILL": true,
}

// funcKeywords are keywords that still take a parenthesised argument
// list with no space: COUNT(*), CAST(x AS INT).
var funcKeywords = map[string]bool{
	"COUNT": true, "SUM": true, "AVG": true, "MIN": true, "MAX": true,
	"COALESCE": true, "CAST": true,
}

func upperWord(t token) string {
	if t.kind != tokWord {
		return ""
	}
	return strings.ToUpper(t.text)
}

// clauseAt reports whether toks[i:] starts a major clause that should
// begin a new line, and how many tokens the clause keyword spans.
func clauseAt(toks []token, i int) (span int, ok bool) {
	w := upperWord(toks[i])
	next := ""
	if i+1 < len(toks) {
		next = upperWord(toks[i+1])
	}
	switch w {
	case "SELECT", "FROM", "WHERE", "HAVING", "LIMIT", "OFFSET",
		"VALUES", "RETURNING", "UNION", "INTERSECT", "EXCEPT":
		if next == "ALL" && (w == "UNION" || w == "INTERSECT" || w == "EXCEPT") {
			return 2, true
		}
		return 1, true
	case "GROUP", "ORDER":
		if next == "BY" {
			return 2, true
		}
	case "INSERT":
		if next == "INTO" {
			return 2, true
		}
		return 1, true
	case "DELETE":
		if next == "FROM" {
			return 2, true
		}
		return 1, true
	case "UPDATE":
		return 1, true
	case "JOIN":
		return 1, true
	case "INNER", "CROSS", "NATURAL":
		if next == "JOIN" {
			return 2, true
		}
	case "LEFT", "RIGHT", "FULL":
		// Only a clause when it leads into a JOIN; span covers it.
		for j := i + 1; j < len(toks) && j <= i+2; j++ {
			if upperWord(toks[j]) == "JOIN" {
				return j - i + 1, true
			}
			if upperWord(toks[j]) != "OUTER" {
				break
			}
		}
	case "SET":
		return 1, true
	}
	return 0, false
}

// FormatSQL uppercases keywords, puts major clauses on their own
// lines and indents clause bodies. String literals, quoted
// identifiers and comments are preserved verbatim. Formatting is
// idempotent: FormatSQL(FormatSQL(x)) == FormatSQL(x).
func FormatSQL(sql string) string {
	toks := tokenizeSQL(sql)
	if len(toks) == 0 {
		return ""
	}
	var b strings.Builder
	depth := 0     // parenthesis depth
	caseDepth := 0 // open CASE expressions
	lineStart := true
	needSpace := false
	afterComma := false // next token starts an indented continuation line
	pendingClause := false

	indent := func(extra int) string {
		return strings.Repeat("  ", depth+caseDepth+extra)
	}
	newline := func(extra int) {
		b.WriteString("\n")
		b.WriteString(indent(extra))
		lineStart = true
		needSpace = false
	}
	writeTok := func(text string) {
		if needSpace && !lineStart {
			b.WriteString(" ")
		}
		b.WriteString(text)
		lineStart = false
		needSpace = true
	}

	for i := 0; i < len(toks); i++ {
		t := toks[i]
		w := upperWord(t)

		if t.kind == tokComment {
			if !lineStart {
				b.WriteString(" ")
			} else {
				b.WriteString(indent(1))
			}
			b.WriteString(t.text)
			lineStart = false
			needSpace = true
			if strings.HasPrefix(t.text, "--") {
				newline(1)
				afterComma = false
			}
			continue
		}

		if t.text == ";" {
			b.WriteString(";")
			lineStart = false
			needSpace = false
			if i+1 < len(toks) {
				b.WriteString("\n\n")
				lineStart = true
			}
			afterComma = false
			pendingClause = false
			continue
		}

		// CASE layout.
		if w == "WHEN" || w == "ELSE" {
			newline(1)
			writeTok(w)
			afterComma = false
			continue
		}
		if w == "END" && caseDepth > 0 {
			caseDepth--
			newline(1)
			writeTok(w)
			afterComma = false
			continue
		}

		// Major clause starts a new line at base indent; its body is
		// indented on following lines (after commas / AND / OR).
		if span, ok := clauseAt(toks, i); ok && !pendingClause {
			if !lineStart {
				newline(0)
			} else if b.Len() > 0 {
				// Already at line start (e.g. after a comment): re-indent.
				trimTrailingSpaces(&b)
				b.WriteString(indent(0))
			}
			parts := make([]string, span)
			for j := 0; j < span; j++ {
				parts[j] = strings.ToUpper(toks[i+j].text)
			}
			writeTok(strings.Join(parts, " "))
			i += span - 1
			afterComma = false
			pendingClause = true // body continues on this line first
			continue
		}
		pendingClause = false

		if (w == "AND" || w == "OR") && depth == 0 {
			newline(1)
			writeTok(w)
			afterComma = false
			continue
		}

		if afterComma {
			newline(1)
			afterComma = false
		}

		switch {
		case t.text == "(":
			// Function call: no space before (. Keyword/operator: space.
			prevIsFunc := false
			if i > 0 && toks[i-1].kind == tokWord &&
				(!sqlKeywords[upperWord(toks[i-1])] || funcKeywords[upperWord(toks[i-1])]) {
				prevIsFunc = true
			}
			if prevIsFunc {
				needSpace = false
			}
			writeTok("(")
			depth++
			needSpace = false
		case t.text == ")":
			depth = max(depth-1, 0)
			needSpace = false
			writeTok(")")
		case t.text == ",":
			needSpace = false
			writeTok(",")
			if depth == 0 {
				afterComma = true
			} else {
				needSpace = true
			}
		case t.text == "." || t.text == "::":
			needSpace = false
			writeTok(t.text)
			needSpace = false
		case t.kind == tokWord && sqlKeywords[w]:
			writeTok(w)
			if w == "CASE" {
				caseDepth++
			}
		default:
			writeTok(t.text)
		}
	}
	return strings.TrimRight(b.String(), " \t\n")
}

func trimTrailingSpaces(b *strings.Builder) {
	s := b.String()
	trimmed := strings.TrimRight(s, " \t")
	if len(trimmed) != len(s) {
		b.Reset()
		b.WriteString(trimmed)
	}
}

// LintSQL runs the Phase 9 lint rules over one SQL text (possibly
// several statements). It is a heuristic token scan: string and
// comment contents never trigger rules.
func LintSQL(sql string) []model.LintWarning {
	toks := tokenizeSQL(sql)
	warnings := []model.LintWarning{}
	add := func(rule, msg, severity string, pos int) {
		warnings = append(warnings, model.LintWarning{
			Rule: rule, Message: msg, Severity: severity, Position: pos})
	}

	// Split into statements on top-level semicolons.
	var stmts [][]token
	var cur []token
	depth := 0
	for _, t := range toks {
		if t.text == "(" {
			depth++
		}
		if t.text == ")" {
			depth = max(depth-1, 0)
		}
		if t.text == ";" && depth == 0 {
			stmts = append(stmts, cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	stmts = append(stmts, cur)

	for _, stmt := range stmts {
		lintStatement(stmt, add)
	}
	return warnings
}

func lintStatement(toks []token, add func(rule, msg, severity string, pos int)) {
	// Significant tokens (comments dropped for rule logic).
	sig := make([]token, 0, len(toks))
	for _, t := range toks {
		if t.kind != tokComment {
			sig = append(sig, t)
		}
	}
	if len(sig) == 0 {
		return
	}
	depths := make([]int, len(sig))
	d := 0
	for i, t := range sig {
		if t.text == ")" {
			d = max(d-1, 0)
		}
		depths[i] = d
		if t.text == "(" {
			d++
		}
	}
	first := upperWord(sig[0])
	hasTop := func(word string) bool {
		for i, t := range sig {
			if depths[i] == 0 && upperWord(t) == word {
				return true
			}
		}
		return false
	}

	if (first == "UPDATE" || first == "DELETE") && !hasTop("WHERE") {
		add("missing-where", first+" without a WHERE clause affects every row", "warning", sig[0].pos)
	}
	if first == "SELECT" && !hasTop("LIMIT") && !hasTop("TOP") && !hasTop("FETCH") {
		add("select-no-limit", "SELECT without LIMIT can return the whole table", "info", sig[0].pos)
	}

	for i, t := range sig {
		w := upperWord(t)
		prev := ""
		if i > 0 {
			prev = upperWord(sig[i-1])
			if prev == "" {
				prev = sig[i-1].text
			}
		}
		switch {
		case t.text == "*" && (prev == "SELECT" || prev == "," || prev == "DISTINCT" || prev == "."):
			// prev "." is t.*; COUNT(*) has prev "(" and a*b has an
			// identifier before *, both excluded above.
			add("select-star", "SELECT * fetches every column — list the columns you need", "warning", t.pos)
		case w == "JOIN":
			// CROSS/NATURAL JOIN need no ON. Otherwise an ON/USING must
			// appear before the next JOIN or clause at the same depth.
			kind := ""
			if i > 0 {
				kind = upperWord(sig[i-1])
				if kind == "OUTER" && i > 1 {
					kind = upperWord(sig[i-2])
				}
			}
			if kind == "CROSS" || kind == "NATURAL" {
				break
			}
			found := false
			for j := i + 1; j < len(sig); j++ {
				if depths[j] < depths[i] {
					break
				}
				if depths[j] == depths[i] {
					jw := upperWord(sig[j])
					if jw == "ON" || jw == "USING" {
						found = true
						break
					}
					if jw == "JOIN" || jw == "WHERE" || jw == "GROUP" ||
						jw == "ORDER" || jw == "LIMIT" || jw == "HAVING" ||
						jw == "UNION" || jw == "LEFT" || jw == "RIGHT" ||
						jw == "INNER" || jw == "FULL" || jw == "CROSS" {
						break
					}
				}
			}
			if !found {
				add("join-without-on", "JOIN without ON/USING produces a cross join", "warning", t.pos)
			}
		case (w == "LIKE" || w == "ILIKE") && i+1 < len(sig) && sig[i+1].kind == tokString:
			lit := sig[i+1].text
			if len(lit) > 1 && lit[1] == '%' {
				add("like-leading-wildcard", "LIKE with a leading % cannot use a normal index", "warning", sig[i+1].pos)
			}
		case t.text == "!=":
			add("not-equal-operator", "!= is non-standard SQL — <> works everywhere", "info", t.pos)
		case isComparison(t.text) && i > 0 && i+1 < len(sig):
			left, right := sig[i-1], sig[i+1]
			if (left.kind == tokString && right.kind == tokNumber) ||
				(left.kind == tokNumber && right.kind == tokString) {
				add("implicit-cast", "Comparing a string literal with a numeric literal forces an implicit cast", "warning", t.pos)
			}
		}
	}
}

func isComparison(s string) bool {
	switch s {
	case "=", "<", ">", "<=", ">=", "<>", "!=":
		return true
	}
	return false
}

// FormatAndLint is the pure core of the FormatAndLint binding.
func FormatAndLint(sql string) model.FormatLintResult {
	return model.FormatLintResult{Formatted: FormatSQL(sql), Warnings: LintSQL(sql)}
}
