// Package backup writes a whole-database dump: VACUUM INTO for
// SQLite, SHOW CREATE TABLE + INSERT batches for MySQL, and a
// reconstructed CREATE TABLE + INSERT batches + FK ALTERs for
// PostgreSQL. There is deliberately no restore: loading a dump back
// is done with the database's own tools.
//
// Fidelity limits (also written into dump headers):
//   - MySQL: SHOW CREATE TABLE is authoritative for tables; views are
//     emitted from SHOW CREATE TABLE too but carry no data. Triggers,
//     routines, events and grants are not dumped.
//   - PostgreSQL: CREATE TABLE is reconstructed from column metadata
//     (types via format_type, NOT NULL, defaults, primary key) plus
//     non-PK indexes and FK constraints. Sequences behind
//     nextval(...) defaults, identity/serial sequence state, check
//     constraints, RLS policies, triggers, extensions, custom types
//     and view definitions are NOT reconstructed — use pg_dump for a
//     production-grade backup.
//   - SQLite: VACUUM INTO produces a complete, consistent copy of the
//     database file (works on read-only connections too).
//
// On any error or cancellation the partial file is removed.
package backup

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/export"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
)

// ProgressFunc receives cumulative rows/bytes as the dump streams.
type ProgressFunc func(rows, bytes int64)

// Dump writes a backup of the session database to path (created or
// truncated; parent directory must exist). detail/incoming lookups go
// through the schema service so identifiers stay whitelisted.
func Dump(ctx context.Context, db *sql.DB, d drivers.Dialect, svc *schema.Service, sqlitePath, path string, progress ProgressFunc) (model.BackupResult, error) {
	result, err := dump(ctx, db, d, svc, sqlitePath, path, progress)
	if err != nil {
		// Never leave a partial dump that looks like a backup.
		_ = os.Remove(path)
		return model.BackupResult{}, err
	}
	if info, statErr := os.Stat(path); statErr == nil {
		result.Bytes = info.Size()
	}
	result.FilePath = path
	return result, nil
}

func dump(ctx context.Context, db *sql.DB, d drivers.Dialect, svc *schema.Service, sqlitePath, path string, progress ProgressFunc) (model.BackupResult, error) {
	switch d.Name() {
	case "sqlite":
		return dumpSQLite(ctx, db, svc, sqlitePath, path, progress)
	case "mysql":
		return dumpMySQL(ctx, db, d, svc, path, progress)
	case "postgres":
		return dumpPostgres(ctx, db, d, svc, path, progress)
	case "oracle":
		return dumpOracle(ctx, db, d, svc, path, progress)
	default:
		return model.BackupResult{}, model.NewError("unsupported_driver",
			"Backup is not supported for driver: "+d.Name(), "", false)
	}
}

func report(progress ProgressFunc, rows, bytes int64) {
	if progress != nil {
		progress(rows, bytes)
	}
}

// --- SQLite: VACUUM INTO ---

func dumpSQLite(ctx context.Context, db *sql.DB, svc *schema.Service, sqlitePath, path string, progress ProgressFunc) (model.BackupResult, error) {
	tables, err := svc.Tables(ctx)
	if err != nil {
		return model.BackupResult{}, err
	}
	// Count tables/rows up front for the result summary (views carry
	// no data of their own and are not counted).
	var result model.BackupResult
	for _, t := range tables {
		if t.Type == "view" {
			continue
		}
		result.Tables++
		var n int64
		countSQL := "SELECT COUNT(*) FROM " + drivers.SQLite{}.QuoteIdent(t.Name)
		if err := db.QueryRowContext(ctx, countSQL).Scan(&n); err != nil {
			return model.BackupResult{}, err
		}
		result.Rows += n
	}
	report(progress, result.Rows, 0)

	// VACUUM INTO refuses an existing destination.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return model.BackupResult{}, err
	}
	vacuum := "VACUUM INTO '" + strings.ReplaceAll(path, "'", "''") + "'"
	if _, err := db.ExecContext(ctx, vacuum); err != nil {
		if ctx.Err() != nil {
			return model.BackupResult{}, ctx.Err()
		}
		// Fallback: a separate read-only connection to the file.
		// (VACUUM INTO normally works read-only; this covers a
		// session connection in a bad state.)
		if sqlitePath == "" {
			return model.BackupResult{}, err
		}
		ro, openErr := sql.Open("sqlite",
			"file:"+sqlitePath+"?mode=ro&_pragma=busy_timeout(5000)")
		if openErr != nil {
			return model.BackupResult{}, err
		}
		defer ro.Close()
		ro.SetMaxOpenConns(1)
		if _, err := ro.ExecContext(ctx, vacuum); err != nil {
			return model.BackupResult{}, err
		}
	}
	if info, err := os.Stat(path); err == nil {
		report(progress, result.Rows, info.Size())
	}
	return result, nil
}

// --- Shared SQL-dump machinery (MySQL / PostgreSQL) ---

type dumpWriter struct {
	file *os.File
	buf  *bufio.Writer
	rows int64
}

func newDumpWriter(path string) (*dumpWriter, error) {
	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	return &dumpWriter{file: file, buf: bufio.NewWriterSize(file, 64*1024)}, nil
}

func (w *dumpWriter) writeString(s string) error {
	_, err := w.buf.WriteString(s)
	return err
}

func (w *dumpWriter) bytes() int64 {
	info, err := w.file.Stat()
	if err != nil {
		return int64(w.buf.Buffered())
	}
	return info.Size() + int64(w.buf.Buffered())
}

func (w *dumpWriter) close() error {
	if err := w.buf.Flush(); err != nil {
		w.file.Close()
		return err
	}
	return w.file.Close()
}

func (w *dumpWriter) abort() {
	w.file.Close()
}

// dumpTableData streams one table's rows as INSERT batches through the
// shared export writer, reporting progress as rows accumulate.
func dumpTableData(ctx context.Context, db *sql.DB, d drivers.Dialect, detail model.TableDetail, w *dumpWriter, progress ProgressFunc) error {
	cols := make([]string, len(detail.Columns))
	for i, c := range detail.Columns {
		cols[i] = d.QuoteIdent(c.Name)
	}
	rows, err := db.QueryContext(ctx,
		"SELECT "+strings.Join(cols, ", ")+" FROM "+d.QuoteIdent(detail.Table.Name))
	if err != nil {
		return err
	}
	defer rows.Close()
	stream, err := export.New(w.buf, "sql", d, detail.Table.Name, detail.Columns)
	if err != nil {
		return err
	}
	raw := make([]any, len(detail.Columns))
	ptrs := make([]any, len(detail.Columns))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if err := stream.WriteRow(raw); err != nil {
			return err
		}
		w.rows++
		if w.rows%1000 == 0 {
			if err := stream.Flush(); err != nil {
				return err
			}
			report(progress, w.rows, w.bytes())
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := stream.Close(); err != nil {
		return err
	}
	report(progress, w.rows, w.bytes())
	return nil
}

func dumpHeader(dialectName string) string {
	return fmt.Sprintf("-- Database Engineering Studio backup (%s) generated %s\n",
		dialectName, time.Now().UTC().Format(time.RFC3339))
}

// --- MySQL ---

func dumpMySQL(ctx context.Context, db *sql.DB, d drivers.Dialect, svc *schema.Service, path string, progress ProgressFunc) (model.BackupResult, error) {
	tables, err := svc.Tables(ctx)
	if err != nil {
		return model.BackupResult{}, err
	}
	w, err := newDumpWriter(path)
	if err != nil {
		return model.BackupResult{}, err
	}
	fail := func(err error) (model.BackupResult, error) {
		w.abort()
		return model.BackupResult{}, err
	}
	header := dumpHeader("mysql") +
		"-- Tables via SHOW CREATE TABLE + INSERT batches. Views carry no data.\n" +
		"-- Triggers, routines, events and grants are not included.\n" +
		"SET FOREIGN_KEY_CHECKS=0;\nSET UNIQUE_CHECKS=0;\n\n"
	if err := w.writeString(header); err != nil {
		return fail(err)
	}
	var result model.BackupResult
	// Base tables first (with data), views last so their definitions
	// resolve against the restored tables.
	ordered := append([]model.TableInfo(nil), tables...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Type != "view" && ordered[j].Type == "view"
	})
	for _, t := range ordered {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		createSQL, err := mysqlCreateStatement(ctx, db, d, t.Name)
		if err != nil {
			return fail(err)
		}
		ddl := "DROP TABLE IF EXISTS " + d.QuoteIdent(t.Name) + ";\n"
		if t.Type == "view" {
			ddl = "DROP VIEW IF EXISTS " + d.QuoteIdent(t.Name) + ";\n"
		}
		if err := w.writeString(ddl + createSQL + ";\n\n"); err != nil {
			return fail(err)
		}
		if t.Type == "view" {
			continue
		}
		result.Tables++
		detail, err := svc.Describe(ctx, t.Name)
		if err != nil {
			return fail(err)
		}
		if err := dumpTableData(ctx, db, d, detail, w, progress); err != nil {
			return fail(err)
		}
		if err := w.writeString("\n"); err != nil {
			return fail(err)
		}
	}
	if err := w.writeString("SET UNIQUE_CHECKS=1;\nSET FOREIGN_KEY_CHECKS=1;\n"); err != nil {
		return fail(err)
	}
	if err := w.close(); err != nil {
		return model.BackupResult{}, err
	}
	result.Rows = w.rows
	return result, nil
}

// mysqlCreateStatement returns the CREATE statement from SHOW CREATE
// TABLE (second column; for views it is the CREATE VIEW text).
func mysqlCreateStatement(ctx context.Context, db *sql.DB, d drivers.Dialect, table string) (string, error) {
	rows, err := db.QueryContext(ctx, "SHOW CREATE TABLE "+d.QuoteIdent(table))
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", err
		}
		return "", model.NewError("unknown_table", "Table not found: "+table, "", false)
	}
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	raw := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return "", err
	}
	if len(raw) < 2 {
		return "", model.NewError("backup_failed",
			"SHOW CREATE TABLE returned no definition for "+table, "", false)
	}
	switch v := raw[1].(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return fmt.Sprintf("%v", v), nil
	}
}

// --- PostgreSQL ---

func dumpPostgres(ctx context.Context, db *sql.DB, d drivers.Dialect, svc *schema.Service, path string, progress ProgressFunc) (model.BackupResult, error) {
	tables, err := svc.Tables(ctx)
	if err != nil {
		return model.BackupResult{}, err
	}
	w, err := newDumpWriter(path)
	if err != nil {
		return model.BackupResult{}, err
	}
	fail := func(err error) (model.BackupResult, error) {
		w.abort()
		return model.BackupResult{}, err
	}
	header := dumpHeader("postgres") +
		"-- CREATE TABLE reconstructed from column metadata (types, NOT NULL,\n" +
		"-- defaults, primary key) + indexes + FK constraints + INSERT batches.\n" +
		"-- NOT included: sequences behind nextval defaults, check constraints,\n" +
		"-- triggers, RLS policies, extensions, custom types, view definitions.\n" +
		"-- Use pg_dump for a production-grade backup.\n\n"
	if err := w.writeString(header); err != nil {
		return fail(err)
	}
	var result model.BackupResult
	var fkAlters []string
	for _, t := range tables {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if t.Type == "view" {
			if err := w.writeString(
				"-- View " + d.QuoteIdent(t.Name) + " skipped (definition not reconstructed).\n\n"); err != nil {
				return fail(err)
			}
			continue
		}
		detail, err := svc.Describe(ctx, t.Name)
		if err != nil {
			return fail(err)
		}
		result.Tables++
		if err := w.writeString("DROP TABLE IF EXISTS " + d.QuoteIdent(t.Name) + " CASCADE;\n" +
			postgresCreateTable(d, detail) + "\n"); err != nil {
			return fail(err)
		}
		for _, stmt := range postgresIndexStatements(d, detail) {
			if err := w.writeString(stmt + "\n"); err != nil {
				return fail(err)
			}
		}
		if err := w.writeString("\n"); err != nil {
			return fail(err)
		}
		if err := dumpTableData(ctx, db, d, detail, w, progress); err != nil {
			return fail(err)
		}
		if err := w.writeString("\n"); err != nil {
			return fail(err)
		}
		fkAlters = append(fkAlters, postgresFKStatements(d, detail)...)
	}
	// FKs after all data, so insert order never violates a constraint.
	for _, stmt := range fkAlters {
		if err := w.writeString(stmt + "\n"); err != nil {
			return fail(err)
		}
	}
	if err := w.close(); err != nil {
		return model.BackupResult{}, err
	}
	result.Rows = w.rows
	return result, nil
}

// postgresCreateTable reconstructs CREATE TABLE from column metadata.
// Column types come from format_type (e.g. "character varying(255)"),
// so they are valid DDL as-is; defaults are the pg_get_expr text.
func postgresCreateTable(d drivers.Dialect, detail model.TableDetail) string {
	var lines []string
	var pk []model.ColumnInfo
	for _, col := range detail.Columns {
		typ := col.Type
		if typ == "" {
			typ = "text"
		}
		line := "    " + d.QuoteIdent(col.Name) + " " + typ
		if col.HasDefault && col.DefaultValue != "" {
			line += " DEFAULT " + col.DefaultValue
		}
		if col.NotNull {
			line += " NOT NULL"
		}
		lines = append(lines, line)
		if col.PK {
			pk = append(pk, col)
		}
	}
	if len(pk) > 0 {
		sort.SliceStable(pk, func(i, j int) bool { return pk[i].PKPosition < pk[j].PKPosition })
		names := make([]string, len(pk))
		for i, col := range pk {
			names[i] = d.QuoteIdent(col.Name)
		}
		lines = append(lines, "    PRIMARY KEY ("+strings.Join(names, ", ")+")")
	}
	return "CREATE TABLE " + d.QuoteIdent(detail.Table.Name) + " (\n" +
		strings.Join(lines, ",\n") + "\n);"
}

// postgresIndexStatements renders non-PK indexes. The primary-key index
// (conventionally <table>_pkey over exactly the PK columns) is skipped
// because the PK clause already creates it.
func postgresIndexStatements(d drivers.Dialect, detail model.TableDetail) []string {
	var pkCols []string
	for _, col := range detail.Columns {
		if col.PK {
			pkCols = append(pkCols, col.Name)
		}
	}
	var stmts []string
	for _, ix := range detail.Indexes {
		if len(ix.Columns) == 0 {
			continue // expression index: columns not reconstructable
		}
		if ix.Unique && sameStrings(ix.Columns, pkCols) &&
			(strings.HasSuffix(ix.Name, "_pkey") || d.Name() == "oracle") {
			continue
		}
		unique := ""
		if ix.Unique {
			unique = "UNIQUE "
		}
		cols := make([]string, len(ix.Columns))
		for i, c := range ix.Columns {
			cols[i] = d.QuoteIdent(c)
		}
		stmts = append(stmts, "CREATE "+unique+"INDEX "+d.QuoteIdent(ix.Name)+
			" ON "+d.QuoteIdent(detail.Table.Name)+" ("+strings.Join(cols, ", ")+");")
	}
	return stmts
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// postgresFKStatements renders ALTER TABLE ... ADD CONSTRAINT for each
// FK constraint (grouped by ID, composite keys included). Constraint
// names are synthesised; the original names are not in the metadata.
func postgresFKStatements(d drivers.Dialect, detail model.TableDetail) []string {
	var order []int
	byID := map[int][]model.FKInfo{}
	for _, fk := range detail.ForeignKeys {
		if _, ok := byID[fk.ID]; !ok {
			order = append(order, fk.ID)
		}
		byID[fk.ID] = append(byID[fk.ID], fk)
	}
	var stmts []string
	for _, id := range order {
		fks := byID[id]
		from := make([]string, len(fks))
		to := make([]string, len(fks))
		for i, fk := range fks {
			from[i] = d.QuoteIdent(fk.FromColumn)
			to[i] = d.QuoteIdent(fk.ToColumn)
		}
		constraint := fmt.Sprintf("fk_%s_%d", detail.Table.Name, id)
		stmt := "ALTER TABLE " + d.QuoteIdent(detail.Table.Name) +
			" ADD CONSTRAINT " + d.QuoteIdent(constraint) +
			" FOREIGN KEY (" + strings.Join(from, ", ") + ")" +
			" REFERENCES " + d.QuoteIdent(fks[0].ToTable) +
			" (" + strings.Join(to, ", ") + ")"
		// Oracle FKs have no ON UPDATE action.
		if action := fkActionClause("ON UPDATE", fks[0].OnUpdate); action != "" && d.Name() != "oracle" {
			stmt += " " + action
		}
		if action := fkActionClause("ON DELETE", fks[0].OnDelete); action != "" {
			stmt += " " + action
		}
		stmts = append(stmts, stmt+";")
	}
	return stmts
}

func fkActionClause(prefix, action string) string {
	action = strings.ToUpper(strings.TrimSpace(action))
	switch action {
	case "", "NO ACTION":
		return ""
	case "CASCADE", "RESTRICT", "SET NULL", "SET DEFAULT":
		return prefix + " " + action
	}
	return ""
}

// --- Oracle ---
//
// Reconstructed like the PostgreSQL dump: CREATE TABLE from
// column metadata (our Oracle type rendering is valid DDL) +
// indexes + FK constraints + single-row INSERT batches. DROP
// TABLE IF EXISTS needs Oracle 23ai+; on older versions remove
// those lines before restoring into a schema where the tables do
// not exist yet. NOT included: sequences/identity restart values,
// check constraints, triggers, PL/SQL, grants, view definitions.
// Use Data Pump (expdp) for a production-grade backup.
func dumpOracle(ctx context.Context, db *sql.DB, d drivers.Dialect, svc *schema.Service, path string, progress ProgressFunc) (model.BackupResult, error) {
	tables, err := svc.Tables(ctx)
	if err != nil {
		return model.BackupResult{}, err
	}
	w, err := newDumpWriter(path)
	if err != nil {
		return model.BackupResult{}, err
	}
	fail := func(err error) (model.BackupResult, error) {
		w.abort()
		return model.BackupResult{}, err
	}
	header := dumpHeader("oracle") +
		"-- CREATE TABLE reconstructed from column metadata + indexes +\n" +
		"-- FK constraints + INSERT statements. DROP TABLE IF EXISTS\n" +
		"-- needs Oracle 23ai+ (remove those lines on older versions).\n" +
		"-- NOT included: sequences, check constraints, triggers, PL/SQL,\n" +
		"-- grants, view definitions. Use Data Pump for production backups.\n\n"
	if err := w.writeString(header); err != nil {
		return fail(err)
	}
	var result model.BackupResult
	var fkAlters []string
	for _, t := range tables {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if t.Type == "view" {
			if err := w.writeString(
				"-- View " + d.QuoteIdent(t.Name) + " skipped (definition not reconstructed).\n\n"); err != nil {
				return fail(err)
			}
			continue
		}
		detail, err := svc.Describe(ctx, t.Name)
		if err != nil {
			return fail(err)
		}
		result.Tables++
		if err := w.writeString("DROP TABLE IF EXISTS " + d.QuoteIdent(t.Name) + " CASCADE CONSTRAINTS;\n" +
			postgresCreateTable(d, detail) + "\n"); err != nil {
			return fail(err)
		}
		for _, stmt := range postgresIndexStatements(d, detail) {
			if err := w.writeString(stmt + "\n"); err != nil {
				return fail(err)
			}
		}
		if err := w.writeString("\n"); err != nil {
			return fail(err)
		}
		if err := dumpTableData(ctx, db, d, detail, w, progress); err != nil {
			return fail(err)
		}
		if err := w.writeString("\n"); err != nil {
			return fail(err)
		}
		fkAlters = append(fkAlters, postgresFKStatements(d, detail)...)
	}
	for _, stmt := range fkAlters {
		if err := w.writeString(stmt + "\n"); err != nil {
			return fail(err)
		}
	}
	if err := w.close(); err != nil {
		return model.BackupResult{}, err
	}
	result.Rows = w.rows
	return result, nil
}
