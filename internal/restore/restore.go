// Package restore previews and executes SQL dumps (the app's own
// MySQL/PostgreSQL backups, mysqldump, pg_dump plain format, SQLite
// .dump) and SQLite database-file backups. Nothing executes without a
// preview plus typed confirmation handled by the app layer; this
// package re-checks confirmation before running.
//
// Safety: read-only targets are always rejected (the 3-layer read-only
// model is not bypassed by a restore confirm). Execution stops at the
// first error. SQLite/PostgreSQL run in a transaction (dump BEGIN/
// COMMIT are skipped and replaced by ours; CONCURRENTLY/VACUUM break
// out briefly). MySQL DDL implicitly commits, so MySQL restores are
// sequential and a failure can leave earlier statements applied — the
// result reports exactly how many executed.
package restore

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"
)

const maxDumpBytes = 256 << 20 // 256 MB plain-SQL cap

type statement struct {
	sql         string
	kind        string
	table       string
	destructive bool
}

type parsedDump struct {
	statements []statement
	sqliteFile bool
	tables     []string
	bytes      int64
}

func isSQLiteFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	header := make([]byte, 16)
	n, _ := f.Read(header)
	return n == 16 && string(header) == "SQLite format 3\x00"
}

var (
	insertTableRe = regexp.MustCompile(`(?is)^\s*(?:INSERT|REPLACE)\s+(?:IGNORE\s+)?INTO\s+["'` + "`" + `\[]?([A-Za-z_][\w$]*)`)
	createTableRe = regexp.MustCompile(`(?is)^\s*CREATE\s+(?:TEMP(?:ORARY)?\s+)?(?:TABLE|VIEW|INDEX|UNIQUE\s+INDEX)\s+(?:IF\s+NOT\s+EXISTS\s+)?["'` + "`" + `\[]?([A-Za-z_][\w$]*)`)
	copyRe        = regexp.MustCompile(`(?is)^COPY\s+["']?([A-Za-z_][\w$]*)["']?\s*(?:\(([^)]*)\))?\s+FROM\s+stdin`)
)

func classifyStatement(d drivers.Dialect, sqlText string) statement {
	kind := string(d.Classify(sqlText))
	analysis := drivers.AnalyzeStatement(sqlText)
	table := analysis.TargetTable
	if table == "" {
		if m := insertTableRe.FindStringSubmatch(sqlText); m != nil {
			table = m[1]
		} else if m := createTableRe.FindStringSubmatch(sqlText); m != nil {
			table = m[1]
		}
	}
	upper := strings.ToUpper(sqlText)
	destructive := analysis.NeedsConfirm == "type-name" ||
		strings.HasPrefix(strings.TrimSpace(upper), "DROP ") ||
		strings.HasPrefix(strings.TrimSpace(upper), "TRUNCATE") ||
		(analysis.Kind == "delete" && !analysis.HasWhere) ||
		(analysis.Kind == "update" && !analysis.HasWhere) ||
		strings.Contains(upper, "DROP COLUMN") ||
		strings.Contains(upper, "DROP TABLE")
	return statement{sql: sqlText, kind: kind, table: table, destructive: destructive}
}

// preprocessDump handles dump-tool syntax the generic splitter cannot:
// MySQL DELIMITER blocks, pg_dump COPY ... FROM stdin data, and psql
// meta-commands (\connect, \restrict, ...). COPY data becomes INSERT
// batches; everything else is returned as SQL text for splitting.
func preprocessDump(d drivers.Dialect, text string) []statement {
	var out []statement
	var sqlBuf strings.Builder
	flush := func() {
		if strings.TrimSpace(sqlBuf.String()) == "" {
			sqlBuf.Reset()
			return
		}
		for _, span := range query.SplitStatements(d.Name(), sqlBuf.String()) {
			out = append(out, classifyStatement(d, span.SQL))
		}
		sqlBuf.Reset()
	}
	lines := strings.SplitAfter(text, "\n")
	delimiter := ";"
	var delimBuf strings.Builder
	inDelim := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		// MySQL DELIMITER directive.
		if d.Name() == "mysql" && strings.HasPrefix(strings.ToUpper(trimmed), "DELIMITER ") {
			flush()
			delimiter = strings.TrimSpace(trimmed[len("DELIMITER "):])
			inDelim = delimiter != ";"
			continue
		}
		if inDelim {
			delimBuf.WriteString(line)
			if strings.HasSuffix(strings.TrimSpace(delimBuf.String()), delimiter) {
				stmt := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(delimBuf.String()), delimiter))
				if stmt != "" {
					out = append(out, classifyStatement(d, stmt))
				}
				delimBuf.Reset()
			}
			continue
		}
		// psql meta-commands are client-side; skip them.
		if d.Name() == "postgres" && strings.HasPrefix(trimmed, `\`) && !strings.HasPrefix(trimmed, `\.`) {
			continue
		}
		// pg_dump COPY data block.
		if d.Name() == "postgres" {
			if m := copyRe.FindStringSubmatch(trimmed); m != nil {
				flush()
				table := m[1]
				var cols []string
				if strings.TrimSpace(m[2]) != "" {
					for _, c := range strings.Split(m[2], ",") {
						cols = append(cols, strings.Trim(strings.TrimSpace(c), `"`))
					}
				}
				var batch []string
				flushBatch := func() {
					if len(batch) == 0 {
						return
					}
					colSQL := ""
					if len(cols) > 0 {
						quoted := make([]string, len(cols))
						for j, c := range cols {
							quoted[j] = d.QuoteIdent(c)
						}
						colSQL = " (" + strings.Join(quoted, ", ") + ")"
					}
					stmt := "INSERT INTO " + d.QuoteIdent(table) + colSQL +
						" VALUES " + strings.Join(batch, ", ")
					out = append(out, statement{sql: stmt, kind: "insert", table: table})
					batch = nil
				}
				for i++; i < len(lines); i++ {
					dataLine := strings.TrimRight(lines[i], "\r\n")
					if dataLine == `\.` {
						break
					}
					fields := strings.Split(dataLine, "\t")
					literals := make([]string, len(fields))
					for j, f := range fields {
						if f == `\N` {
							literals[j] = "NULL"
						} else {
							literals[j] = "'" + strings.ReplaceAll(copyUnescape(f), "'", "''") + "'"
						}
					}
					batch = append(batch, "("+strings.Join(literals, ", ")+")")
					if len(batch) >= 100 {
						flushBatch()
					}
				}
				flushBatch()
				continue
			}
		}
		sqlBuf.WriteString(line)
	}
	if delimBuf.Len() > 0 && strings.TrimSpace(delimBuf.String()) != "" {
		out = append(out, classifyStatement(d, strings.TrimSpace(delimBuf.String())))
	}
	flush()
	return out
}

func copyUnescape(s string) string {
	replacer := strings.NewReplacer(
		`\t`, "\t", `\n`, "\n", `\r`, "\r", `\\`, `\`,
		`\b`, "\b", `\f`, "\f", `\v`, "\v",
	)
	return replacer.Replace(s)
}

func parse(path string, d drivers.Dialect) (*parsedDump, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, model.NewError("restore_unreadable",
			"Could not open the backup file — check the path", err.Error(), true)
	}
	if info.Size() == 0 {
		return nil, model.NewError("invalid_restore", "The backup file is empty", path, false)
	}
	if isSQLiteFile(path) {
		if d.Name() != "sqlite" {
			return nil, model.NewError("invalid_restore",
				"This is a SQLite database file — it can only be restored into a SQLite connection", path, false)
		}
		tables, err := sqliteFileTables(path)
		if err != nil {
			return nil, err
		}
		return &parsedDump{sqliteFile: true, tables: tables, bytes: info.Size()}, nil
	}
	if info.Size() > maxDumpBytes {
		return nil, model.NewError("invalid_restore",
			"SQL dump is larger than the 256 MB restore cap — load it with the database's own tools", path, false)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, model.NewError("restore_unreadable",
			"Could not read the backup file", err.Error(), true)
	}
	stmts := preprocessDump(d, string(raw))
	// Drop transaction control: execution supplies its own where the
	// dialect supports it, and a stray BEGIN would poison a pooled
	// connection on failure.
	filtered := stmts[:0]
	for _, stmt := range stmts {
		upper := strings.ToUpper(strings.TrimSpace(stmt.sql))
		if upper == "BEGIN" || upper == "BEGIN TRANSACTION" || upper == "COMMIT" ||
			upper == "ROLLBACK" || strings.HasPrefix(upper, "START TRANSACTION") {
			continue
		}
		filtered = append(filtered, stmt)
	}
	if len(filtered) == 0 {
		return nil, model.NewError("invalid_restore",
			"No SQL statements found in this file — is it a plain-SQL dump?", path, false)
	}
	return &parsedDump{statements: filtered, bytes: info.Size()}, nil
}

func sqliteFileTables(path string) ([]string, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT name FROM sqlite_master
		WHERE type IN ('table','view') AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY name`)
	if err != nil {
		return nil, model.NewError("invalid_restore",
			"Could not read this SQLite backup file", err.Error(), false)
	}
	defer rows.Close()
	tables := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

// Preview summarises a dump without executing anything.
func Preview(path string, d drivers.Dialect, profile model.Profile) (model.RestorePreview, error) {
	parsed, err := parse(path, d)
	if err != nil {
		return model.RestorePreview{}, err
	}
	preview := model.RestorePreview{
		FilePath: path, Bytes: parsed.bytes,
		Tables: []string{}, DestructivePreview: []string{}, Kinds: []string{},
		Warnings: []string{}, TargetProfile: profile.Name,
		TargetReadOnly:   profile.ReadOnly,
		TargetProduction: strings.EqualFold(profile.Color, "prod"),
	}
	preview.RequiresExtraConfirm = preview.TargetReadOnly || preview.TargetProduction
	if parsed.sqliteFile {
		preview.StatementCount = len(parsed.tables)
		preview.Tables = parsed.tables
		preview.DestructiveCount = len(parsed.tables)
		preview.Kinds = []string{"sqlite-file: 1"}
		preview.Warnings = append(preview.Warnings,
			"SQLite file restore replaces every table/view in the target database with the backup's contents, in one transaction.")
		for _, t := range parsed.tables {
			if len(preview.DestructivePreview) < 10 {
				preview.DestructivePreview = append(preview.DestructivePreview, "Replace table "+t)
			}
		}
		return preview, nil
	}
	preview.StatementCount = len(parsed.statements)
	tableSet := map[string]bool{}
	kindCounts := map[string]int{}
	for _, stmt := range parsed.statements {
		kindCounts[stmt.kind]++
		if stmt.table != "" {
			tableSet[stmt.table] = true
		}
		if stmt.destructive {
			preview.DestructiveCount++
			if len(preview.DestructivePreview) < 10 {
				text := strings.Join(strings.Fields(stmt.sql), " ")
				if len(text) > 160 {
					text = text[:160] + "…"
				}
				preview.DestructivePreview = append(preview.DestructivePreview, text)
			}
		}
	}
	for table := range tableSet {
		preview.Tables = append(preview.Tables, table)
	}
	sort.Strings(preview.Tables)
	kinds := make([]string, 0, len(kindCounts))
	for kind := range kindCounts {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		preview.Kinds = append(preview.Kinds, fmt.Sprintf("%s: %d", kind, kindCounts[kind]))
	}
	if d.Name() == "mysql" {
		preview.Warnings = append(preview.Warnings,
			"MySQL DDL implicitly commits — a failure midway can leave earlier statements applied.")
	}
	if preview.DestructiveCount > 0 {
		preview.Warnings = append(preview.Warnings,
			fmt.Sprintf("%d destructive statement(s) (DROP/TRUNCATE/unfiltered DELETE or UPDATE) will run.", preview.DestructiveCount))
	}
	return preview, nil
}

// ProgressFunc receives executed/total after each statement batch.
type ProgressFunc func(executed, total int64)

// Apply executes a confirmed restore. Confirmation is re-checked here:
// ConfirmText must equal the profile name, production/read-only targets
// need ExtraConfirm, and read-only targets are then still rejected.
func Apply(ctx context.Context, db *sql.DB, d drivers.Dialect,
	profile model.Profile, req model.RestoreRequest, progress ProgressFunc) (model.RestoreResult, error) {
	if strings.TrimSpace(req.ConfirmText) != profile.Name {
		return model.RestoreResult{}, model.NewError("confirm_required",
			"Type the target profile name ("+profile.Name+") to confirm the restore", "", false)
	}
	if (profile.ReadOnly || strings.EqualFold(profile.Color, "prod")) && !req.ExtraConfirm {
		return model.RestoreResult{}, model.NewError("confirm_required",
			"This target is production-labelled or read-only — tick the extra confirmation to continue", "", false)
	}
	if profile.ReadOnly {
		return model.RestoreResult{}, model.NewError("read_only",
			"This connection is read-only — restore is disabled. Turn off read-only in the profile first if you really mean to overwrite it", "", false)
	}
	parsed, err := parse(req.FilePath, d)
	if err != nil {
		return model.RestoreResult{}, err
	}
	start := time.Now()
	if parsed.sqliteFile {
		result, err := applySQLiteFile(ctx, db, req.FilePath, parsed, progress)
		result.DurationMs = time.Since(start).Milliseconds()
		return result, err
	}
	result := model.RestoreResult{FilePath: req.FilePath, Total: len(parsed.statements)}
	execErr := executeStatements(ctx, db, d, parsed.statements, func(done int) {
		result.Executed = done
		if progress != nil {
			progress(int64(done), int64(result.Total))
		}
	})
	result.DurationMs = time.Since(start).Milliseconds()
	if execErr != nil {
		result.Error = execErr.Error()
		return result, execErr
	}
	return result, nil
}

func executeStatements(ctx context.Context, db *sql.DB, d drivers.Dialect,
	stmts []statement, progress func(done int)) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	transactional := d.Name() != "mysql"
	var tx *sql.Tx
	begin := func() error {
		if !transactional || tx != nil {
			return nil
		}
		var err error
		tx, err = conn.BeginTx(ctx, nil)
		return err
	}
	commit := func() error {
		if tx == nil {
			return nil
		}
		err := tx.Commit()
		tx = nil
		return err
	}
	rollback := func() {
		if tx != nil {
			_ = tx.Rollback()
			tx = nil
		}
	}
	// Reset session state a dump may have changed, on this connection.
	defer func() {
		resetCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		switch d.Name() {
		case "mysql":
			_, _ = conn.ExecContext(resetCtx, "SET FOREIGN_KEY_CHECKS=1")
			_, _ = conn.ExecContext(resetCtx, "SET UNIQUE_CHECKS=1")
		case "sqlite":
			_, _ = conn.ExecContext(resetCtx, "PRAGMA foreign_keys=ON")
		case "postgres":
			_, _ = conn.ExecContext(resetCtx, "RESET ALL")
		}
	}()
	if err := begin(); err != nil {
		return err
	}
	for i, stmt := range stmts {
		if err := ctx.Err(); err != nil {
			rollback()
			return err
		}
		upper := strings.ToUpper(stmt.sql)
		// Statements that cannot run inside a transaction block.
		if transactional && (strings.Contains(upper, "CONCURRENTLY") ||
			strings.HasPrefix(strings.TrimSpace(upper), "VACUUM")) {
			if err := commit(); err != nil {
				return err
			}
			if _, err := conn.ExecContext(ctx, stmt.sql); err != nil {
				return fmt.Errorf("statement %d of %d failed: %w", i+1, len(stmts), err)
			}
			if err := begin(); err != nil {
				return err
			}
		} else {
			exec := conn.ExecContext
			if tx != nil {
				exec = tx.ExecContext
			}
			if _, err := exec(ctx, stmt.sql); err != nil {
				rollback()
				return fmt.Errorf("statement %d of %d failed: %w", i+1, len(stmts), err)
			}
		}
		progress(i + 1)
	}
	return commit()
}

// applySQLiteFile replaces the target's schema/data with the backup
// file's, via ATTACH, in one transaction.
func applySQLiteFile(ctx context.Context, db *sql.DB, path string,
	parsed *parsedDump, progress ProgressFunc) (model.RestoreResult, error) {
	result := model.RestoreResult{FilePath: path, Total: len(parsed.tables)}
	conn, err := db.Conn(ctx)
	if err != nil {
		return result, err
	}
	defer conn.Close()
	attach := "ATTACH DATABASE '" + strings.ReplaceAll(path, "'", "''") + "' AS dbqb_restore_src"
	if _, err := conn.ExecContext(ctx, attach); err != nil {
		return result, err
	}
	defer conn.ExecContext(context.Background(), "DETACH DATABASE dbqb_restore_src")
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return result, err
	}
	defer conn.ExecContext(context.Background(), "PRAGMA foreign_keys=ON")

	type object struct{ typ, name, sql string }
	collect := func(query string) ([]object, error) {
		rows, err := conn.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []object
		for rows.Next() {
			var o object
			var sqlText sql.NullString
			if err := rows.Scan(&o.typ, &o.name, &sqlText); err != nil {
				return nil, err
			}
			o.sql = sqlText.String
			out = append(out, o)
		}
		return out, rows.Err()
	}
	source, err := collect(`SELECT type, name, sql FROM dbqb_restore_src.sqlite_master
		WHERE name NOT LIKE 'sqlite\_%' ESCAPE '\' AND sql IS NOT NULL
		ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'index' THEN 1 WHEN 'trigger' THEN 2 ELSE 3 END, name`)
	if err != nil {
		return result, err
	}
	existing, err := collect(`SELECT type, name, sql FROM sqlite_master
		WHERE name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY CASE type WHEN 'view' THEN 0 WHEN 'trigger' THEN 1 WHEN 'index' THEN 2 ELSE 3 END, name`)
	if err != nil {
		return result, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	quote := drivers.SQLite{}.QuoteIdent
	for _, o := range existing {
		kind := strings.ToUpper(o.typ)
		if kind != "TABLE" && kind != "VIEW" && kind != "INDEX" && kind != "TRIGGER" {
			continue
		}
		if _, err := tx.ExecContext(ctx, "DROP "+kind+" IF EXISTS "+quote(o.name)); err != nil {
			return result, fmt.Errorf("dropping existing %s %s: %w", o.typ, o.name, err)
		}
	}
	done := 0
	for _, o := range source {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if o.typ == "table" {
			if _, err := tx.ExecContext(ctx, o.sql); err != nil {
				return result, fmt.Errorf("creating table %s: %w", o.name, err)
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO "+quote(o.name)+" SELECT * FROM dbqb_restore_src."+quote(o.name)); err != nil {
				return result, fmt.Errorf("copying table %s: %w", o.name, err)
			}
			done++
			result.Executed = done
			if progress != nil {
				progress(int64(done), int64(result.Total))
			}
		}
	}
	for _, o := range source {
		if o.typ == "table" {
			continue
		}
		if _, err := tx.ExecContext(ctx, o.sql); err != nil {
			return result, fmt.Errorf("creating %s %s: %w", o.typ, o.name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	committed = true
	return result, nil
}
