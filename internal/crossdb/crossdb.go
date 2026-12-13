// Package crossdb implements cross-database reads:
//
//   - SQLite ATTACH: extra local files attached (read-only) to a
//     dedicated single-connection handle for a SQLite session, so
//     schema-qualified queries (aux.users JOIN main.orders) work.
//     ATTACH is per-connection in SQLite, hence the dedicated
//     handle instead of the session pool.
//   - Federated join: fetch a table/SELECT result from two
//     profiles (any SQL drivers) and hash-join in memory on key
//     columns, with an honest row cap per side.
//
// Everything here is read-only: attached files open mode=ro and
// cross queries must classify as SELECT.
package crossdb

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"

	_ "modernc.org/sqlite"
)

// DefaultCap / MaxCap bound federated join inputs and output.
const (
	DefaultCap = 10000
	MaxCap     = 50000
)

var aliasRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// Attachments owns one dedicated SQLite connection with zero or
// more attached files.
type Attachments struct {
	mu       sync.Mutex
	db       *sql.DB
	mainPath string
	attached map[string]string // alias -> path
	order    []string
}

// Open creates the dedicated handle for a SQLite session file.
// The main file opens read-only when the profile is read-only;
// attached files are always read-only.
func Open(mainPath string, readOnly bool) (*Attachments, error) {
	if strings.TrimSpace(mainPath) == "" {
		return nil, model.NewError("invalid_profile",
			"Cross-database attach needs a SQLite file session", "", false)
	}
	dsn := sqliteURI(mainPath, readOnly)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &Attachments{
		db: db, mainPath: mainPath, attached: map[string]string{},
	}, nil
}

func sqliteURI(path string, readOnly bool) string {
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{}
	if readOnly {
		q.Set("mode", "ro")
	}
	q.Set("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()
	return u.String()
}

func (a *Attachments) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.db.Close()
}

// Attach adds one file under alias (read-only). The file must
// exist; alias must be a plain identifier, not main/temp.
func (a *Attachments) Attach(ctx context.Context, path, alias string) ([]model.AttachedDB, error) {
	alias = strings.TrimSpace(alias)
	path = strings.TrimSpace(path)
	if !aliasRe.MatchString(alias) ||
		strings.EqualFold(alias, "main") || strings.EqualFold(alias, "temp") {
		return nil, model.NewError("invalid_alias",
			"Alias must be a plain identifier (letters, digits, underscore) and not main/temp", "", false)
	}
	if path == "" {
		return nil, model.NewError("invalid_path",
			"Attached file path is required", "", false)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, model.NewError("db_not_found",
			"Attached file not found: "+path, err.Error(), true)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.attached[alias]; exists {
		return nil, model.NewError("invalid_alias",
			"Alias "+alias+" is already attached — detach it first", "", false)
	}
	uri := sqliteURI(path, true)
	stmt := "ATTACH DATABASE '" + strings.ReplaceAll(uri, "'", "''") +
		"' AS " + drivers.SQLite{}.QuoteIdent(alias)
	if _, err := a.db.ExecContext(ctx, stmt); err != nil {
		return nil, err
	}
	// Prove it is a database now, not at first query.
	var name string
	probe := "SELECT name FROM " + drivers.SQLite{}.QuoteIdent(alias) +
		".sqlite_master LIMIT 1"
	if err := a.db.QueryRowContext(ctx, probe).Scan(&name); err != nil &&
		err != sql.ErrNoRows {
		_, _ = a.db.ExecContext(ctx, "DETACH DATABASE "+
			drivers.SQLite{}.QuoteIdent(alias))
		return nil, model.NewError("not_a_database",
			"Attached file is not a SQLite database: "+path, err.Error(), false)
	}
	a.attached[alias] = path
	a.order = append(a.order, alias)
	return a.listLocked(), nil
}

// Detach removes one attached file.
func (a *Attachments) Detach(ctx context.Context, alias string) ([]model.AttachedDB, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.attached[alias]; !exists {
		return nil, model.NewError("invalid_alias",
			"Alias "+alias+" is not attached", "", false)
	}
	if _, err := a.db.ExecContext(ctx, "DETACH DATABASE "+
		drivers.SQLite{}.QuoteIdent(alias)); err != nil {
		return nil, err
	}
	delete(a.attached, alias)
	for i, name := range a.order {
		if name == alias {
			a.order = append(a.order[:i], a.order[i+1:]...)
			break
		}
	}
	return a.listLocked(), nil
}

// List returns attached files in attach order.
func (a *Attachments) List() []model.AttachedDB {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.listLocked()
}

func (a *Attachments) listLocked() []model.AttachedDB {
	out := []model.AttachedDB{}
	for _, alias := range a.order {
		out = append(out, model.AttachedDB{Alias: alias, Path: a.attached[alias]})
	}
	return out
}

// Tables lists tables/views in one schema ("" or "main" = the
// session file, otherwise an attached alias).
func (a *Attachments) Tables(ctx context.Context, alias string) ([]model.TableInfo, error) {
	schema := strings.TrimSpace(alias)
	if schema == "" {
		schema = "main"
	}
	if schema != "main" && !aliasRe.MatchString(schema) {
		return nil, model.NewError("invalid_alias", "Unknown schema: "+alias, "", false)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if schema != "main" {
		if _, exists := a.attached[schema]; !exists {
			return nil, model.NewError("invalid_alias",
				"Alias "+schema+" is not attached", "", false)
		}
	}
	rows, err := a.db.QueryContext(ctx,
		"SELECT name, type FROM "+drivers.SQLite{}.QuoteIdent(schema)+
			".sqlite_master WHERE type IN ('table','view') "+
			"AND name NOT LIKE 'sqlite\\_%' ESCAPE '\\' ORDER BY type, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := []model.TableInfo{}
	for rows.Next() {
		var t model.TableInfo
		if err := rows.Scan(&t.Name, &t.Type); err != nil {
			return nil, err
		}
		t.RowEstimate = -1
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

// RunQuery executes one SELECT across main + attached schemas.
// Anything else is rejected before execution.
func (a *Attachments) RunQuery(ctx context.Context, sqlText string, cap int) (model.QueryResult, error) {
	if cap <= 0 {
		cap = query.ResultCap
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return query.RunQueryCap(ctx, a.db, drivers.SQLite{}, sqlText, true,
		30*time.Second, cap)
}

// --- Federated join ---

// NormalizeCap clamps a requested cap to [1, MaxCap], defaulting
// when unset.
func NormalizeCap(cap int) int {
	if cap <= 0 {
		return DefaultCap
	}
	if cap > MaxCap {
		return MaxCap
	}
	return cap
}

// Join hash-joins two fetched results on key columns. NULL keys
// never match (SQL semantics). Duplicate keys cross-multiply.
// Output stops at cap rows with Truncated set — the caller must
// surface that, never present a partial join as complete.
func Join(leftCols []string, leftRows [][]model.Cell,
	rightCols []string, rightRows [][]model.Cell,
	leftKey, rightKey, joinType string, cap int) (model.FederatedJoinResult, error) {
	cap = NormalizeCap(cap)
	joinType = strings.ToLower(strings.TrimSpace(joinType))
	if joinType == "" {
		joinType = "inner"
	}
	if joinType != "inner" && joinType != "left" {
		return model.FederatedJoinResult{}, model.NewError("invalid_join",
			"Join type must be inner or left", "", false)
	}
	leftIdx := columnIndex(leftCols, leftKey)
	if leftIdx < 0 {
		return model.FederatedJoinResult{}, model.NewError("invalid_join",
			"Left key column not found: "+leftKey+
				" (columns: "+strings.Join(leftCols, ", ")+")", "", false)
	}
	rightIdx := columnIndex(rightCols, rightKey)
	if rightIdx < 0 {
		return model.FederatedJoinResult{}, model.NewError("invalid_join",
			"Right key column not found: "+rightKey+
				" (columns: "+strings.Join(rightCols, ", ")+")", "", false)
	}
	columns := make([]string, 0, len(leftCols)+len(rightCols))
	for _, c := range leftCols {
		columns = append(columns, "left."+c)
	}
	for _, c := range rightCols {
		columns = append(columns, "right."+c)
	}
	// Build side: right rows by normalized key.
	byKey := map[string][]int{}
	for i, row := range rightRows {
		if rightIdx >= len(row) {
			continue
		}
		key, ok := normalizeKey(row[rightIdx])
		if !ok {
			continue
		}
		byKey[key] = append(byKey[key], i)
	}
	result := model.FederatedJoinResult{
		Columns: columns, Rows: [][]model.Cell{},
		LeftRows: len(leftRows), RightRows: len(rightRows),
	}
	nullRow := make([]model.Cell, len(rightCols))
	for i := range nullRow {
		nullRow[i] = model.Cell{Kind: "null"}
	}
	for _, left := range leftRows {
		var matches []int
		if leftIdx < len(left) {
			if key, ok := normalizeKey(left[leftIdx]); ok {
				matches = byKey[key]
			}
		}
		if len(matches) == 0 {
			if joinType == "left" {
				if len(result.Rows) >= cap {
					result.Truncated = true
					break
				}
				result.Rows = append(result.Rows, appendRow(left, nullRow))
			}
			continue
		}
		for _, ri := range matches {
			if len(result.Rows) >= cap {
				result.Truncated = true
				break
			}
			result.Rows = append(result.Rows, appendRow(left, rightRows[ri]))
		}
		if result.Truncated {
			break
		}
	}
	if result.Truncated {
		result.Note = fmt.Sprintf(
			"Join output truncated at the %d-row cap — narrow a side with a WHERE clause or raise the cap (max %d).",
			cap, MaxCap)
	}
	return result, nil
}

func appendRow(left, right []model.Cell) []model.Cell {
	row := make([]model.Cell, 0, len(left)+len(right))
	row = append(row, left...)
	row = append(row, right...)
	return row
}

func columnIndex(cols []string, name string) int {
	for i, c := range cols {
		if c == name {
			return i
		}
	}
	for i, c := range cols {
		if strings.EqualFold(c, name) {
			return i
		}
	}
	return -1
}

// normalizeKey renders a cell as a join key. Numbers compare by
// value across int/decimal/float (1 = 1.0); text compares exact;
// NULL never matches.
func normalizeKey(cell model.Cell) (string, bool) {
	switch cell.Kind {
	case "null":
		return "", false
	case "int", "decimal", "float":
		if rat, ok := new(big.Rat).SetString(strings.TrimSpace(cell.Value)); ok {
			return "n:" + rat.RatString(), true
		}
		if f, err := strconv.ParseFloat(cell.Value, 64); err == nil {
			return "n:" + strconv.FormatFloat(f, 'g', -1, 64), true
		}
		return "n:" + cell.Value, true
	case "bool":
		return "b:" + strings.ToLower(cell.Value), true
	default:
		return "s:" + cell.Value, true
	}
}

// RenderExport renders a join result as CSV or JSON text for
// SaveTextFile. CSV cells get the spreadsheet formula guard.
func RenderExport(result model.FederatedJoinResult, format string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "csv":
		var b strings.Builder
		w := csv.NewWriter(&b)
		if err := w.Write(result.Columns); err != nil {
			return "", err
		}
		for _, row := range result.Rows {
			record := make([]string, len(row))
			for i, cell := range row {
				record[i] = csvCell(cell)
			}
			if err := w.Write(record); err != nil {
				return "", err
			}
		}
		w.Flush()
		return b.String(), w.Error()
	case "json":
		objects := make([]map[string]any, 0, len(result.Rows))
		for _, row := range result.Rows {
			obj := map[string]any{}
			for i, col := range result.Columns {
				if i < len(row) {
					obj[col] = jsonCell(row[i])
				}
			}
			objects = append(objects, obj)
		}
		raw, err := json.MarshalIndent(objects, "", "  ")
		if err != nil {
			return "", err
		}
		return string(raw) + "\n", nil
	default:
		return "", model.NewError("invalid_export",
			"Cross-database export format must be csv or json", "", false)
	}
}

func csvCell(cell model.Cell) string {
	if cell.Kind == "null" {
		return ""
	}
	text := cell.Value
	if cell.Kind == "text" || cell.Kind == "json" {
		if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
			return "'" + text
		}
	}
	return text
}

func jsonCell(cell model.Cell) any {
	switch cell.Kind {
	case "null":
		return nil
	case "int":
		if n, err := strconv.ParseInt(cell.Value, 10, 64); err == nil {
			return n
		}
		return cell.Value
	case "float", "decimal":
		if f, err := strconv.ParseFloat(cell.Value, 64); err == nil {
			return f
		}
		return cell.Value
	case "bool":
		return cell.Value == "true"
	default:
		return cell.Value
	}
}

// SortedAliases is a small helper for deterministic UI lists.
func SortedAliases(list []model.AttachedDB) []string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = a.Alias
	}
	sort.Strings(out)
	return out
}
