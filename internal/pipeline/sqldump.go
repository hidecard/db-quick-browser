package pipeline

import (
	"fmt"
	"os"
	"strings"

	"dbquickbrowser/internal/model"
)

// readSQLDump parses INSERT INTO t (cols) VALUES (...),(...); rows
// from a SQL dump file. Only INSERT rows are a pipeline source —
// DDL/other statements are ignored and counted in the note. String
// literals support ” escaping and backslash escapes; numbers,
// NULL, TRUE/FALSE are recognised. This is a data reader, never an
// executor: nothing from the dump runs as SQL.
func readSQLDump(path string) (Source, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Source{}, model.NewError("db_not_found", "SQL dump file not found — check the path", err.Error(), true)
	}
	text := string(data)
	src := Source{}
	ignored := 0
	pos := 0
	for pos < len(text) {
		stmt, next := nextStatement(text, pos)
		pos = next
		trimmed := strings.TrimSpace(stmt)
		if trimmed == "" {
			continue
		}
		cols, rows, ok := parseInsert(trimmed)
		if !ok {
			ignored++
			continue
		}
		if len(src.Columns) == 0 {
			src.Columns = cols
			src.Types = make([]string, len(cols))
			for i := range src.Types {
				src.Types[i] = "SQL dump value"
			}
		}
		for _, row := range rows {
			if len(src.Rows) >= MaxRows {
				src.Note = fmt.Sprintf("Source capped at %d rows for one run.", MaxRows)
				break
			}
			// Align to the first INSERT's column list by name.
			aligned := make([]string, len(src.Columns))
			nulls := make([]bool, len(src.Columns))
			for i := range nulls {
				nulls[i] = true
			}
			for j, col := range cols {
				for i, want := range src.Columns {
					if strings.EqualFold(col, want) && j < len(row) {
						aligned[i] = row[j].text
						nulls[i] = row[j].isNull
					}
				}
			}
			src.Rows = append(src.Rows, aligned)
			src.Nulls = append(src.Nulls, nulls)
		}
	}
	if len(src.Columns) == 0 {
		return Source{}, model.NewError("invalid_pipeline",
			"No INSERT INTO ... (columns) VALUES rows found in the SQL dump", path, false)
	}
	if ignored > 0 {
		note := fmt.Sprintf("%d non-INSERT statement(s) in the dump were ignored (data reader only, nothing executed).", ignored)
		if src.Note != "" {
			src.Note += " " + note
		} else {
			src.Note = note
		}
	}
	return src, nil
}

// nextStatement splits at top-level semicolons, respecting strings
// and -- / /* */ comments.
func nextStatement(text string, pos int) (string, int) {
	start := pos
	inString := byte(0)
	for i := pos; i < len(text); i++ {
		c := text[i]
		if inString != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == inString {
				if i+1 < len(text) && text[i+1] == inString {
					i++
					continue
				}
				inString = 0
			}
			continue
		}
		switch {
		case c == '\'' || c == '"' || c == '`':
			inString = c
		case c == '-' && i+1 < len(text) && text[i+1] == '-':
			for i < len(text) && text[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return text[start:], len(text)
			}
			i += 2 + end + 1
		case c == ';':
			return text[start:i], i + 1
		}
	}
	return text[start:], len(text)
}

type dumpCell struct {
	text   string
	isNull bool
}

func parseInsert(stmt string) ([]string, [][]dumpCell, bool) {
	upper := strings.ToUpper(stmt)
	if !strings.HasPrefix(upper, "INSERT") {
		return nil, nil, false
	}
	rest := strings.TrimSpace(stmt[len("INSERT"):])
	// Optional modifiers (IGNORE, INTO, OR REPLACE...).
	for {
		word, tail := firstWord(rest)
		switch strings.ToUpper(word) {
		case "INTO", "IGNORE", "OR", "REPLACE", "ABORT", "FAIL", "ROLLBACK":
			rest = strings.TrimSpace(tail)
		default:
			goto table
		}
	}
table:
	// Table name (possibly schema-qualified / quoted), then (columns).
	open := strings.Index(rest, "(")
	if open < 0 {
		return nil, nil, false
	}
	closeIdx := matchingParen(rest, open)
	if closeIdx < 0 {
		return nil, nil, false
	}
	cols := []string{}
	for _, col := range strings.Split(rest[open+1:closeIdx], ",") {
		col = strings.Trim(strings.TrimSpace(col), "\"`[]")
		if col != "" {
			cols = append(cols, col)
		}
	}
	if len(cols) == 0 {
		return nil, nil, false
	}
	tail := strings.TrimSpace(rest[closeIdx+1:])
	if len(tail) < 6 || !strings.EqualFold(tail[:6], "VALUES") {
		return nil, nil, false
	}
	tail = strings.TrimSpace(tail[6:])
	rows := [][]dumpCell{}
	for strings.HasPrefix(tail, "(") {
		end := matchingParen(tail, 0)
		if end < 0 {
			break
		}
		rows = append(rows, parseValues(tail[1:end]))
		tail = strings.TrimSpace(tail[end+1:])
		tail = strings.TrimSpace(strings.TrimPrefix(tail, ","))
	}
	if len(rows) == 0 {
		return nil, nil, false
	}
	return cols, rows, true
}

func firstWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	i := strings.IndexAny(s, " \t\r\n(")
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

func matchingParen(s string, open int) int {
	depth := 0
	inString := byte(0)
	for i := open; i < len(s); i++ {
		c := s[i]
		if inString != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == inString {
				if i+1 < len(s) && s[i+1] == inString {
					i++
					continue
				}
				inString = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			inString = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseValues(body string) []dumpCell {
	cells := []dumpCell{}
	i := 0
	for i < len(body) {
		for i < len(body) && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r' || body[i] == ',') {
			i++
		}
		if i >= len(body) {
			break
		}
		if body[i] == '\'' || body[i] == '"' {
			quote := body[i]
			i++
			var b strings.Builder
			for i < len(body) {
				c := body[i]
				if c == '\\' && i+1 < len(body) {
					switch body[i+1] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case 'r':
						b.WriteByte('\r')
					default:
						b.WriteByte(body[i+1])
					}
					i += 2
					continue
				}
				if c == quote {
					if i+1 < len(body) && body[i+1] == quote {
						b.WriteByte(quote)
						i += 2
						continue
					}
					i++
					break
				}
				b.WriteByte(c)
				i++
			}
			cells = append(cells, dumpCell{text: b.String()})
			continue
		}
		start := i
		for i < len(body) && body[i] != ',' {
			i++
		}
		token := strings.TrimSpace(body[start:i])
		switch strings.ToUpper(token) {
		case "NULL":
			cells = append(cells, dumpCell{isNull: true})
		case "TRUE":
			cells = append(cells, dumpCell{text: "true"})
		case "FALSE":
			cells = append(cells, dumpCell{text: "false"})
		default:
			cells = append(cells, dumpCell{text: token})
		}
	}
	return cells
}
