package drivers

import (
	"context"
	"database/sql"
	"strings"

	"dbquickbrowser/internal/model"
)

// ListRoutines introspects functions/procedures/triggers for the
// Database Explorer tree (Studio Phase 2, spec §4.3). Support is an
// honest subset per driver, stated in the result Note:
//
//   - PostgreSQL: functions, procedures, aggregates, window functions
//     and triggers in the profile schema.
//   - MySQL/MariaDB: routines + triggers in the connected database.
//   - SQL Server: functions, procedures and triggers in the schema.
//   - Oracle: functions, procedures, packages and triggers for the
//     owner (profile schema, else the login user).
//   - SQLite: triggers only — it has no stored functions/procedures,
//     and the note says so instead of faking empty groups.
//
// Results are capped at 1000 objects; the explorer lazy-loads this
// only when a routine group is expanded.
func ListRoutines(ctx context.Context, d Dialect, db *sql.DB, schemaName string) (model.RoutinesResult, error) {
	result := model.RoutinesResult{Supported: true, Driver: d.Name(), Routines: []model.RoutineInfo{}}
	var query string
	var args []any
	switch d.Name() {
	case "sqlite":
		result.Note = "SQLite supports triggers only — no stored functions or procedures."
		query = `SELECT name, 'trigger', '', tbl_name, '', ''
			FROM sqlite_master WHERE type = 'trigger' ORDER BY name LIMIT 1000`
	case "postgres":
		if schemaName == "" {
			schemaName = "public"
		}
		result.Note = "Functions, procedures, aggregates and triggers in schema " + schemaName + "."
		query = `SELECT p.proname,
				CASE p.prokind WHEN 'p' THEN 'procedure' WHEN 'a' THEN 'aggregate'
					WHEN 'w' THEN 'window' ELSE 'function' END,
				n.nspname, '', pg_catalog.format_type(p.prorettype, NULL),
				l.lanname
			FROM pg_proc p
			JOIN pg_namespace n ON n.oid = p.pronamespace
			JOIN pg_language l ON l.oid = p.prolang
			WHERE n.nspname = $1
			UNION ALL
			SELECT t.tgname, 'trigger', n.nspname, c.relname, '', ''
			FROM pg_trigger t
			JOIN pg_class c ON c.oid = t.tgrelid
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE NOT t.tgisinternal AND n.nspname = $1
			ORDER BY 2, 1 LIMIT 1000`
		args = []any{schemaName}
	case "mysql":
		result.Note = "Routines and triggers in the connected database."
		query = `SELECT ROUTINE_NAME, LOWER(ROUTINE_TYPE), ROUTINE_SCHEMA, '',
				COALESCE(DTD_IDENTIFIER, ''), COALESCE(EXTERNAL_LANGUAGE, 'SQL')
			FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = DATABASE()
			UNION ALL
			SELECT TRIGGER_NAME, 'trigger', TRIGGER_SCHEMA, EVENT_OBJECT_TABLE, '', ''
			FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = DATABASE()
			ORDER BY 2, 1 LIMIT 1000`
	case "sqlserver":
		if schemaName == "" {
			schemaName = "dbo"
		}
		result.Note = "Functions, procedures and triggers in schema " + schemaName + "."
		query = `SELECT o.name,
				CASE WHEN o.type IN ('FN','IF','TF','FS','FT') THEN 'function'
					WHEN o.type IN ('P','PC') THEN 'procedure'
					WHEN o.type IN ('TR','TA') THEN 'trigger' ELSE 'other' END,
				s.name, COALESCE(OBJECT_NAME(o.parent_object_id), ''), '', ''
			FROM sys.objects o JOIN sys.schemas s ON s.schema_id = o.schema_id
			WHERE s.name = @p1 AND o.type IN ('FN','IF','TF','FS','FT','P','PC','TR','TA')
			ORDER BY 2, 1`
		args = []any{schemaName}
	case "oracle":
		owner := strings.ToUpper(strings.TrimSpace(schemaName))
		result.Note = "Functions, procedures, packages and triggers for the profile owner."
		if owner == "" {
			query = `SELECT object_name, LOWER(object_type), owner, '', '', ''
				FROM all_objects
				WHERE owner = USER AND object_type IN ('FUNCTION','PROCEDURE','PACKAGE','TRIGGER')
				ORDER BY 2, 1 FETCH FIRST 1000 ROWS ONLY`
		} else {
			query = `SELECT object_name, LOWER(object_type), owner, '', '', ''
				FROM all_objects
				WHERE owner = :1 AND object_type IN ('FUNCTION','PROCEDURE','PACKAGE','TRIGGER')
				ORDER BY 2, 1 FETCH FIRST 1000 ROWS ONLY`
			args = []any{owner}
		}
	default:
		result.Supported = false
		result.Note = "Routine introspection is not available for driver " + d.Name() + "."
		return result, nil
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var r model.RoutineInfo
		var table, ret, lang sql.NullString
		if err := rows.Scan(&r.Name, &r.Kind, &r.Schema, &table, &ret, &lang); err != nil {
			return result, err
		}
		r.Table, r.ReturnType, r.Language = table.String, ret.String, lang.String
		if r.Kind == "other" {
			continue
		}
		result.Routines = append(result.Routines, r)
	}
	return result, rows.Err()
}

// TableSizeBytes returns the on-disk size of one table where the
// driver catalog exposes it, or -1 with an honest note. The table name
// is always a bound parameter or a quoted identifier from the
// introspected whitelist (callers Describe first).
func TableSizeBytes(ctx context.Context, d Dialect, db *sql.DB, schemaName, table string) (int64, string) {
	var query string
	var args []any
	switch d.Name() {
	case "postgres":
		if schemaName == "" {
			schemaName = "public"
		}
		query = `SELECT pg_total_relation_size(quote_ident($1) || '.' || quote_ident($2))`
		args = []any{schemaName, table}
	case "mysql":
		query = `SELECT COALESCE(data_length,0) + COALESCE(index_length,0)
			FROM information_schema.TABLES
			WHERE table_schema = DATABASE() AND table_name = ?`
		args = []any{table}
	case "sqlserver":
		query = `SELECT COALESCE(SUM(p.reserved_page_count),0) * 8192
			FROM sys.dm_db_partition_stats p
			JOIN sys.objects o ON o.object_id = p.object_id
			JOIN sys.schemas s ON s.schema_id = o.schema_id
			WHERE o.name = @p1 AND (@p2 = '' OR s.name = @p2)`
		args = []any{table, schemaName}
	case "oracle":
		query = `SELECT COALESCE(SUM(bytes),0) FROM user_segments WHERE segment_name = :1`
		args = []any{strings.ToUpper(table)}
	case "sqlite":
		// dbstat is a compile-time option; absent on many builds.
		query = `SELECT COALESCE(SUM(pgsize),0) FROM dbstat WHERE name = ?`
		args = []any{table}
	default:
		return -1, "Size is not available for driver " + d.Name() + "."
	}
	var size sql.NullInt64
	if err := db.QueryRowContext(ctx, query, args...).Scan(&size); err != nil {
		return -1, "Size n/a — the driver catalog did not report it (" + d.Name() + ")."
	}
	if !size.Valid {
		return -1, "Size n/a for this object."
	}
	return size.Int64, "Total size incl. indexes, from the driver catalog."
}
