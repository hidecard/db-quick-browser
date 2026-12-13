// Package mutate plans and applies safe grid edits (Phase 3). A
// ChangeSet is first planned into parameterized statements — identifiers
// whitelisted against the introspected schema and quoted per dialect,
// values always bound parameters — then previewed (password-like values
// masked) and finally applied in a single transaction that verifies each
// statement affected exactly the expected number of rows, rolling back
// otherwise. Tables without a primary/unique key and views are never
// editable, and read-only sessions are rejected before any SQL is built
// for execution.
package mutate

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Statement is one planned mutation with its bind arguments and the
// display form of those arguments for the preview/audit log.
type Statement struct {
	Kind          string // update | insert | delete
	SQL           string
	Args          []any
	Expected      int64
	DisplayParams []string
	Table         string
}

// Planned is a validated ChangeSet ready to preview or apply.
type Planned struct {
	Statements    []Statement
	Warnings      []string
	TotalExpected int64
}

// sensitiveColumn matches column names whose values are masked in previews
// and the audit log.
var sensitiveColumn = regexp.MustCompile(`(?i)password|passwd|pwd|secret|token|api[_-]?key|private[_-]?key|credential|auth[_-]?(hash|token|key|code)|hash|salt|bearer|(^|_)session($|_)|cookie|cvv|card[_-]?number|credit[_-]?card|ssn|national[_-]?id|(^|_)pin($|_)|otp`)

// Plan validates cs against detail and builds the statements. Order is
// inserts, then updates, then deletes (new parent rows exist before
// updates reference them; deletes go last). Updates sharing an identical
// key are grouped into one UPDATE per row.
func Plan(d drivers.Dialect, detail model.TableDetail, cs model.ChangeSet) (Planned, error) {
	if cs.Table != detail.Table.Name {
		return Planned{}, model.NewError("unknown_table",
			"Change set table does not match the open table: "+cs.Table, "", false)
	}
	if len(cs.Updates) == 0 && len(cs.Inserts) == 0 && len(cs.Deletes) == 0 {
		return Planned{}, model.NewError("empty_changeset",
			"There are no pending changes to apply", "", false)
	}
	// Recompute rather than trusting the cached flags: the key rule lives
	// in one place and a hand-built detail cannot smuggle editability in.
	detail.ComputeEditable()
	if !detail.Editable {
		return Planned{}, model.NewError("not_editable",
			detail.EditReason, "table: "+detail.Table.Name, false)
	}
	byName := map[string]model.ColumnInfo{}
	for _, c := range detail.Columns {
		byName[c.Name] = c
	}
	p := &planner{d: d, detail: detail, byName: byName}

	var planned Planned
	for _, ins := range cs.Inserts {
		stmt, err := p.insert(ins)
		if err != nil {
			return Planned{}, err
		}
		planned.Statements = append(planned.Statements, stmt)
	}
	updates, warnings, err := p.updates(cs.Updates)
	if err != nil {
		return Planned{}, err
	}
	planned.Statements = append(planned.Statements, updates...)
	planned.Warnings = append(planned.Warnings, warnings...)
	for _, del := range cs.Deletes {
		stmt, err := p.delete(del)
		if err != nil {
			return Planned{}, err
		}
		planned.Statements = append(planned.Statements, stmt)
	}
	if n := len(cs.Deletes); n > 0 {
		planned.Warnings = append(planned.Warnings,
			fmt.Sprintf("Deleting %d row(s) from %s. This cannot be undone.", n, detail.Table.Name))
	}
	for _, stmt := range planned.Statements {
		planned.TotalExpected += stmt.Expected
	}
	if planned.Warnings == nil {
		planned.Warnings = []string{}
	}
	return planned, nil
}

// Preview plans cs and renders it for the confirmation modal.
func Preview(d drivers.Dialect, detail model.TableDetail, cs model.ChangeSet) (model.ChangePreview, error) {
	planned, err := Plan(d, detail, cs)
	if err != nil {
		return model.ChangePreview{}, err
	}
	preview := model.ChangePreview{
		Statements:    []model.PreviewStatement{},
		TotalExpected: planned.TotalExpected,
		Warnings:      planned.Warnings,
	}
	for _, stmt := range planned.Statements {
		params := stmt.DisplayParams
		if params == nil {
			params = []string{}
		}
		preview.Statements = append(preview.Statements, model.PreviewStatement{
			Kind: stmt.Kind, SQL: stmt.SQL, Params: params, Table: stmt.Table,
		})
	}
	return preview, nil
}

// Apply executes cs in one transaction. Read-only sessions are rejected
// before planning; every statement must affect exactly its expected row
// count (1) or the whole batch rolls back.
func Apply(ctx context.Context, db *sql.DB, d drivers.Dialect, detail model.TableDetail, cs model.ChangeSet, readOnly bool) (model.ApplyResult, error) {
	if readOnly {
		return model.ApplyResult{}, model.NewError("read_only",
			"This connection is read-only — edits are disabled", "", false)
	}
	planned, err := Plan(d, detail, cs)
	if err != nil {
		return model.ApplyResult{}, err
	}
	start := time.Now()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return model.ApplyResult{}, model.NewError("apply_failed",
			"Could not start a transaction — nothing was changed", err.Error(), true)
	}
	var affected int64
	for _, stmt := range planned.Statements {
		res, err := tx.ExecContext(ctx, stmt.SQL, stmt.Args...)
		if err != nil {
			tx.Rollback()
			return model.ApplyResult{}, model.NewError("apply_failed",
				"A change failed and the whole batch was rolled back — nothing was changed",
				err.Error(), false)
		}
		n, err := res.RowsAffected()
		if err != nil {
			tx.Rollback()
			return model.ApplyResult{}, model.NewError("apply_failed",
				"Could not verify how many rows changed — the batch was rolled back",
				err.Error(), false)
		}
		if n != stmt.Expected {
			tx.Rollback()
			return model.ApplyResult{}, model.NewError("affected_mismatch",
				fmt.Sprintf("Expected %s to affect %d row(s) but it affected %d — the whole batch was rolled back, nothing was changed. The row may have been changed or deleted by someone else; refresh and retry.",
					stmt.Kind, stmt.Expected, n),
				stmt.SQL, true)
		}
		affected += n
	}
	if err := tx.Commit(); err != nil {
		return model.ApplyResult{}, model.NewError("apply_failed",
			"Committing the changes failed", err.Error(), true)
	}
	return model.ApplyResult{
		Affected:   affected,
		Statements: len(planned.Statements),
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

type planner struct {
	d      drivers.Dialect
	detail model.TableDetail
	byName map[string]model.ColumnInfo
}

// arg accumulates one bind argument plus its masked display form.
type stmtBuilder struct {
	p       *planner
	args    []any
	display []string
}

// bind converts value for column, appends it, and returns the placeholder.
func (b *stmtBuilder) bind(col model.ColumnInfo, value model.CellValue) (string, error) {
	converted, err := ConvertValue(b.p.d, col, value)
	if err != nil {
		return "", err
	}
	b.args = append(b.args, converted)
	b.display = append(b.display, displayValue(col.Name, value))
	return b.p.d.Placeholder(len(b.args)), nil
}

func (p *planner) column(name string) (model.ColumnInfo, error) {
	col, ok := p.byName[name]
	if !ok {
		return col, model.NewError("unknown_column",
			"Unknown column: "+name, "table: "+p.detail.Table.Name, false)
	}
	return col, nil
}

// keyPredicate validates key (exactly the key columns, no duplicates) and
// builds the WHERE predicate, binding values into b. NULL key values use
// IS NULL (possible for legacy SQLite non-INTEGER primary keys).
func (p *planner) keyPredicate(b *stmtBuilder, key []model.KeyValue) (string, error) {
	ordered, err := OrderedKey(p.detail, key)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(ordered))
	for _, kv := range ordered {
		col := p.byName[kv.Column]
		if kv.Value.IsNull {
			parts = append(parts, p.d.QuoteIdent(kv.Column)+" IS NULL")
			continue
		}
		ph, err := b.bind(col, kv.Value)
		if err != nil {
			return "", err
		}
		parts = append(parts, p.d.QuoteIdent(kv.Column)+" = "+ph)
	}
	return strings.Join(parts, " AND "), nil
}

// OrderedKey validates that key contains exactly the table's key columns
// (set equality, no duplicates, no unknowns) and returns them in key
// order. Exported for row-detail / referenced-by lookups.
func OrderedKey(detail model.TableDetail, key []model.KeyValue) ([]model.KeyValue, error) {
	detail.ComputeEditable()
	if len(detail.KeyColumns) == 0 {
		return nil, model.NewError("not_editable", detail.EditReason,
			"table: "+detail.Table.Name, false)
	}
	byColumn := map[string]model.KeyValue{}
	for _, kv := range key {
		if _, dup := byColumn[kv.Column]; dup {
			return nil, model.NewError("invalid_key",
				"Duplicate key column: "+kv.Column, "", false)
		}
		byColumn[kv.Column] = kv
	}
	if len(byColumn) != len(detail.KeyColumns) {
		return nil, model.NewError("invalid_key",
			fmt.Sprintf("Key must contain exactly the key column(s): %s",
				strings.Join(detail.KeyColumns, ", ")), "", false)
	}
	ordered := make([]model.KeyValue, 0, len(detail.KeyColumns))
	for _, name := range detail.KeyColumns {
		kv, ok := byColumn[name]
		if !ok {
			return nil, model.NewError("invalid_key",
				"Missing key column: "+name, "", false)
		}
		ordered = append(ordered, kv)
	}
	return ordered, nil
}

func (p *planner) insert(ins model.InsertRow) (Statement, error) {
	if len(ins.Values) == 0 {
		return Statement{}, model.NewError("invalid_changeset",
			"An inserted row must set at least one column", "", false)
	}
	b := &stmtBuilder{p: p}
	seen := map[string]bool{}
	var cols, placeholders []string
	for _, kv := range ins.Values {
		col, err := p.column(kv.Column)
		if err != nil {
			return Statement{}, err
		}
		if seen[kv.Column] {
			return Statement{}, model.NewError("invalid_changeset",
				"Duplicate column in inserted row: "+kv.Column, "", false)
		}
		seen[kv.Column] = true
		ph, err := b.bind(col, kv.Value)
		if err != nil {
			return Statement{}, err
		}
		cols = append(cols, p.d.QuoteIdent(kv.Column))
		placeholders = append(placeholders, ph)
	}
	return Statement{
		Kind: "insert",
		SQL: fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
			p.d.QuoteIdent(p.detail.Table.Name),
			strings.Join(cols, ", "), strings.Join(placeholders, ", ")),
		Args: b.args, Expected: 1, DisplayParams: b.display,
		Table: p.detail.Table.Name,
	}, nil
}

func (p *planner) updates(changes []model.CellChange) ([]Statement, []string, error) {
	type group struct {
		key     []model.KeyValue
		changes []model.CellChange
	}
	var groups []*group
	byKey := map[string]*group{}
	seenCell := map[string]bool{}
	keySet := map[string]bool{}
	for _, name := range p.detail.KeyColumns {
		keySet[name] = true
	}
	keyColumnEdited := false
	for _, change := range changes {
		if _, err := p.column(change.Column); err != nil {
			return nil, nil, err
		}
		ordered, err := OrderedKey(p.detail, change.Key)
		if err != nil {
			return nil, nil, err
		}
		sig := keySignature(ordered)
		cellID := sig + "\x00" + change.Column
		if seenCell[cellID] {
			return nil, nil, model.NewError("invalid_changeset",
				"Duplicate pending change for column "+change.Column+" on the same row", "", false)
		}
		seenCell[cellID] = true
		if keySet[change.Column] {
			keyColumnEdited = true
		}
		g, ok := byKey[sig]
		if !ok {
			g = &group{key: ordered}
			byKey[sig] = g
			groups = append(groups, g)
		}
		g.changes = append(g.changes, change)
	}

	statements := []Statement{}
	for _, g := range groups {
		b := &stmtBuilder{p: p}
		var sets []string
		for _, change := range g.changes {
			ph, err := b.bind(p.byName[change.Column], change.Value)
			if err != nil {
				return nil, nil, err
			}
			sets = append(sets, p.d.QuoteIdent(change.Column)+" = "+ph)
		}
		where, err := p.keyPredicate(b, g.key)
		if err != nil {
			return nil, nil, err
		}
		statements = append(statements, Statement{
			Kind: "update",
			SQL: fmt.Sprintf("UPDATE %s SET %s WHERE %s",
				p.d.QuoteIdent(p.detail.Table.Name),
				strings.Join(sets, ", "), where),
			Args: b.args, Expected: 1, DisplayParams: b.display,
			Table: p.detail.Table.Name,
		})
	}
	var warnings []string
	if keyColumnEdited {
		warnings = append(warnings,
			"A key column is being changed — rows in other tables that reference it may be affected.")
	}
	return statements, warnings, nil
}

func (p *planner) delete(del model.DeleteRow) (Statement, error) {
	b := &stmtBuilder{p: p}
	where, err := p.keyPredicate(b, del.Key)
	if err != nil {
		return Statement{}, err
	}
	return Statement{
		Kind: "delete",
		SQL: fmt.Sprintf("DELETE FROM %s WHERE %s",
			p.d.QuoteIdent(p.detail.Table.Name), where),
		Args: b.args, Expected: 1, DisplayParams: b.display,
		Table: p.detail.Table.Name,
	}, nil
}

// keySignature canonically identifies a row key for grouping.
func keySignature(ordered []model.KeyValue) string {
	var sb strings.Builder
	for _, kv := range ordered {
		sb.WriteString(kv.Column)
		sb.WriteByte(0)
		if kv.Value.IsNull {
			sb.WriteString("\x01NULL")
		} else {
			sb.WriteString(kv.Value.Value)
		}
		sb.WriteByte(0)
	}
	return sb.String()
}

// displayValue renders one value for preview/audit: NULL, masked for
// password-like columns, otherwise the raw text.
func displayValue(column string, value model.CellValue) string {
	if value.IsNull {
		return "NULL"
	}
	if sensitiveColumn.MatchString(column) {
		return "•••"
	}
	return value.Value
}

// --- Value conversion ---

var decimalPattern = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

// ConvertValue converts a frontend text value into a typed bind argument
// using the column's declared type. NULL stays NULL; numbers are parsed
// (invalid input is an invalid_value error naming the column); DECIMAL
// keeps its exact string form; booleans bind as bool on PostgreSQL and
// 1/0 elsewhere. Everything else (text, dates, uuid, json) binds as the
// string as-is and the database validates it.
func ConvertValue(d drivers.Dialect, col model.ColumnInfo, value model.CellValue) (any, error) {
	if value.IsNull {
		return nil, nil
	}
	raw := value.Value
	invalid := func(want string) error {
		return model.NewError("invalid_value",
			fmt.Sprintf("Value %q is not a valid %s for column %s", raw, want, col.Name),
			"declared type: "+col.Type, false)
	}
	switch classifyType(col.Type) {
	case typeBool:
		b, ok := parseBool(raw)
		if !ok {
			return nil, invalid("boolean (true/false/1/0)")
		}
		if d.Name() == "postgres" {
			return b, nil
		}
		if b {
			return int64(1), nil
		}
		return int64(0), nil
	case typeInt:
		n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			// Unsigned 64-bit (MySQL BIGINT UNSIGNED) can exceed int64;
			// pass the validated digit string and let the server cast.
			if u, uerr := strconv.ParseUint(strings.TrimSpace(raw), 10, 64); uerr == nil {
				_ = u
				return strings.TrimSpace(raw), nil
			}
			return nil, invalid("integer")
		}
		return n, nil
	case typeFloat:
		f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, invalid("number")
		}
		return f, nil
	case typeDecimal:
		trimmed := strings.TrimSpace(raw)
		if !decimalPattern.MatchString(trimmed) {
			return nil, invalid("decimal number")
		}
		return trimmed, nil
	case typeBytes:
		if decoded, ok := decodeHex(raw); ok {
			return decoded, nil
		}
		// Not hex: treat the text itself as the bytes (e.g. a duplicated
		// row whose blob cell only carried text).
		return []byte(raw), nil
	default:
		return raw, nil
	}
}

func parseBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "t", "1":
		return true, true
	case "false", "f", "0":
		return false, true
	}
	return false, false
}

func decodeHex(raw string) ([]byte, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimPrefix(s, "0X")
	if s == "" {
		return []byte{}, true
	}
	if len(s)%2 != 0 {
		return nil, false
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		n, err := strconv.ParseUint(s[i*2:i*2+2], 16, 8)
		if err != nil {
			return nil, false
		}
		out[i] = byte(n)
	}
	return out, true
}

type columnType int

const (
	typeText columnType = iota
	typeBool
	typeInt
	typeFloat
	typeDecimal
	typeBytes
)

// classifyType buckets a declared type from any of the three dialects.
// Order matters: "double precision" before int checks, tinyint(1) is
// MySQL's boolean, "point" must not match "int".
func classifyType(declared string) columnType {
	t := strings.ToLower(strings.TrimSpace(declared))
	switch {
	case t == "":
		return typeText
	case strings.Contains(t, "bool"):
		return typeBool
	case t == "tinyint(1)" || t == "tinyint(1) unsigned":
		return typeBool
	case strings.Contains(t, "decimal") || strings.Contains(t, "numeric") ||
		strings.HasPrefix(t, "number"):
		return typeDecimal
	case strings.Contains(t, "binary_double") || strings.Contains(t, "binary_float") ||
		strings.Contains(t, "double") || strings.Contains(t, "float") ||
		t == "real" || strings.HasPrefix(t, "real("):
		return typeFloat
	case strings.Contains(t, "blob") || strings.Contains(t, "bytea") ||
		strings.Contains(t, "binary") || strings.HasPrefix(t, "raw"):
		return typeBytes
	case isIntType(t):
		return typeInt
	default:
		return typeText
	}
}

func isIntType(t string) bool {
	// Strip size/precision and trailing words: "bigint unsigned" -> "bigint".
	base := t
	if i := strings.IndexAny(base, "( "); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "int", "integer", "bigint", "smallint", "mediumint", "tinyint",
		"serial", "bigserial", "smallserial", "int2", "int4", "int8",
		"year", "bit":
		return true
	}
	return false
}
