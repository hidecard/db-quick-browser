package backup

// Studio Phase 11: single-table backup (SQL dump on every driver,
// including SQLite — a whole-file copy cannot hold one table) and
// per-table row counts for the backup manifest.

import (
	"context"
	"database/sql"
	"os"
	"sort"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
)

// TableCounts returns row counts for the given tables (all base
// tables when names is empty), sorted by name. Views are skipped:
// they hold no rows of their own.
func TableCounts(ctx context.Context, db *sql.DB, d drivers.Dialect,
	svc *schema.Service, names []string) ([]model.BackupTableCount, error) {
	tables, err := svc.Tables(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, n := range names {
		want[strings.ToLower(n)] = true
	}
	out := []model.BackupTableCount{}
	for _, t := range tables {
		if t.Type == "view" {
			continue
		}
		if len(want) > 0 && !want[strings.ToLower(t.Name)] {
			continue
		}
		var n int64
		if err := db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM "+d.QuoteIdent(t.Name)).Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, model.BackupTableCount{Name: t.Name, Rows: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// DumpTable writes a one-table SQL dump (DROP + CREATE + INSERT
// batches) for sqlite/mysql/postgres/oracle. The table name is
// validated through the schema service whitelist. Partial files are
// removed on error, like Dump.
func DumpTable(ctx context.Context, db *sql.DB, d drivers.Dialect,
	svc *schema.Service, table, path string, progress ProgressFunc) (model.BackupResult, error) {
	result, err := dumpTable(ctx, db, d, svc, table, path, progress)
	if err != nil {
		_ = os.Remove(path)
		return model.BackupResult{}, err
	}
	if info, statErr := os.Stat(path); statErr == nil {
		result.Bytes = info.Size()
	}
	result.FilePath = path
	return result, nil
}

func dumpTable(ctx context.Context, db *sql.DB, d drivers.Dialect,
	svc *schema.Service, table, path string, progress ProgressFunc) (model.BackupResult, error) {
	detail, err := svc.Describe(ctx, table)
	if err != nil {
		return model.BackupResult{}, err
	}
	if detail.Table.Type == "view" {
		return model.BackupResult{}, model.NewError("validation",
			"Table backup needs a base table — "+table+" is a view", "", false)
	}
	w, err := newDumpWriter(path)
	if err != nil {
		return model.BackupResult{}, err
	}
	fail := func(err error) (model.BackupResult, error) {
		w.abort()
		return model.BackupResult{}, err
	}
	header := dumpHeader(d.Name()) +
		"-- Single-table backup of " + d.QuoteIdent(detail.Table.Name) + ".\n"
	var ddl string
	switch d.Name() {
	case "sqlite":
		header += "-- CREATE TABLE is the original sqlite_master definition.\n" +
			"PRAGMA foreign_keys=OFF;\n\n"
		var createSQL sql.NullString
		err := db.QueryRowContext(ctx,
			`SELECT sql FROM sqlite_master WHERE type='table' AND name = ?`,
			detail.Table.Name).Scan(&createSQL)
		if err != nil || !createSQL.Valid {
			return fail(model.NewError("backup_failed",
				"Could not read the CREATE TABLE definition for "+detail.Table.Name, "", false))
		}
		ddl = "DROP TABLE IF EXISTS " + d.QuoteIdent(detail.Table.Name) + ";\n" +
			createSQL.String + ";\n\n"
	case "mysql":
		header += "-- Table via SHOW CREATE TABLE + INSERT batches.\n" +
			"SET FOREIGN_KEY_CHECKS=0;\n\n"
		createSQL, err := mysqlCreateStatement(ctx, db, d, detail.Table.Name)
		if err != nil {
			return fail(err)
		}
		ddl = "DROP TABLE IF EXISTS " + d.QuoteIdent(detail.Table.Name) + ";\n" +
			createSQL + ";\n\n"
	case "postgres", "oracle":
		header += "-- CREATE TABLE reconstructed from column metadata (same limits\n" +
			"-- as the full-database dump for this driver).\n\n"
		drop := "DROP TABLE IF EXISTS " + d.QuoteIdent(detail.Table.Name) + " CASCADE;\n"
		if d.Name() == "oracle" {
			drop = "DROP TABLE IF EXISTS " + d.QuoteIdent(detail.Table.Name) + " CASCADE CONSTRAINTS;\n"
		}
		ddl = drop + postgresCreateTable(d, detail) + "\n"
		for _, stmt := range postgresIndexStatements(d, detail) {
			ddl += stmt + "\n"
		}
		ddl += "\n"
	default:
		w.abort()
		return model.BackupResult{}, model.NewError("unsupported_driver",
			"Table backup is not supported for driver: "+d.Name(), "", false)
	}
	if err := w.writeString(header + ddl); err != nil {
		return fail(err)
	}
	if err := dumpTableData(ctx, db, d, detail, w, progress); err != nil {
		return fail(err)
	}
	// FK constraints after the data (postgres/oracle reconstruction).
	if d.Name() == "postgres" || d.Name() == "oracle" {
		for _, stmt := range postgresFKStatements(d, detail) {
			if err := w.writeString(stmt + "\n"); err != nil {
				return fail(err)
			}
		}
	}
	if d.Name() == "mysql" {
		if err := w.writeString("SET FOREIGN_KEY_CHECKS=1;\n"); err != nil {
			return fail(err)
		}
	}
	if err := w.close(); err != nil {
		return model.BackupResult{}, err
	}
	return model.BackupResult{Tables: 1, Rows: w.rows}, nil
}
