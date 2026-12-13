package perfstats

// Monitoring + health (hardening Group B): currently-running
// queries with a warning threshold, this app's connection-pool
// status, best-effort deadlock counters, and a transparent health
// summary. Everything is SELECT-only catalog reads; each section
// fails independently into an honest note / n/a instead of failing
// the whole call, and health scores are computed only from real
// measurements (see HealthFormula).

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Options carries the user's monitoring settings into Collect.
type Options struct {
	// LongQueryThresholdSec is the running-query warning
	// threshold; <= 0 means the default (30s).
	LongQueryThresholdSec int
}

func (o Options) threshold() int {
	if o.LongQueryThresholdSec <= 0 {
		return 30
	}
	return o.LongQueryThresholdSec
}

// HealthFormula is shown verbatim in the UI so the score is never
// a black box.
const HealthFormula = "Overall = mean of the measured category scores " +
	"(n/a categories are excluded, never guessed). " +
	"Connection: 100 at <=70% of the server connection limit, " +
	"falling linearly to 0 at 100%. " +
	"Index: 100 - 40*(tables without a primary key / tables) " +
	"- 30*(unused indexes / indexes, when usage stats exist). " +
	"Data quality: 100 with no orphan foreign-key rows, else " +
	"100 - 10 per foreign key with orphans - orphan rows (capped " +
	"deduction 50). " +
	"Slow queries: 100/80/60/40/20 for a worst average of " +
	"<=100ms/<=500ms/<=1s/<=5s/>5s, minus 10 per query currently " +
	"running past the long-query threshold (max -30). " +
	"Size: 100 at <=10% database growth across the stored " +
	"snapshots, falling linearly to 0 at 100% growth."

// measurements are the raw health inputs gathered from catalogs.
type measurements struct {
	tables        int64 // -1 unknown
	tablesNoPK    int64
	indexes       int64 // -1 unknown
	unusedIndexes int64 // -1 = usage stats unavailable
	fkTotal       int64 // -1 unknown
	fkChecked     int64
	fkWithOrphans int64
	orphanRows    int64
}

func scalarQuery(ctx context.Context, db *sql.DB, query string, args ...any) (int64, bool) {
	var value sql.NullInt64
	if err := db.QueryRowContext(ctx, query, args...).Scan(&value); err != nil || !value.Valid {
		return -1, false
	}
	return value.Int64, true
}

func schemaOf(profile model.Profile, fallback string) string {
	if profile.Schema != "" {
		return profile.Schema
	}
	return fallback
}

// collectMonitoring fills LongRunning, Pool, Deadlocks and Health
// (size category finalized later by FinalizeHealth once the app
// attaches snapshot history).
func collectMonitoring(ctx context.Context, db *sql.DB, d drivers.Dialect,
	profile model.Profile, stats *model.PerfStats, note func(string, ...any)) {

	pool := db.Stats()
	stats.Pool = model.PerfPoolStatus{
		Open: pool.OpenConnections, InUse: pool.InUse, Idle: pool.Idle,
		WaitCount: pool.WaitCount, WaitDurationMs: pool.WaitDuration.Milliseconds(),
		MaxOpen: pool.MaxOpenConnections, ServerMaxConns: -1,
		Note: "This app's connection pool to the server.",
	}
	stats.LongRunning = []model.PerfLongQuery{}
	stats.Deadlocks = model.PerfDeadlocks{Count: -1}
	m := measurements{tables: -1, indexes: -1, unusedIndexes: -1, fkTotal: -1}

	switch d.Name() {
	case "postgres":
		schema := schemaOf(profile, "public")
		stats.LongRunning = longQueries(ctx, db, `
			SELECT pid::text, usename, datname, state,
				LEFT(query, 500),
				EXTRACT(EPOCH FROM now() - query_start),
				COALESCE(wait_event_type || ': ' || wait_event, '')
			FROM pg_stat_activity
			WHERE datname = current_database() AND state = 'active'
				AND pid <> pg_backend_pid() AND query_start IS NOT NULL
			ORDER BY query_start ASC LIMIT 20`)
		if stats.LongRunning == nil {
			stats.LongRunning = []model.PerfLongQuery{}
			note("Running queries unavailable (pg_stat_activity not readable)")
		}
		if v, ok := scalarQuery(ctx, db,
			`SELECT setting::bigint FROM pg_settings WHERE name = 'max_connections'`); ok {
			stats.Pool.ServerMaxConns = v
		}
		if v, ok := scalarQuery(ctx, db,
			`SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()`); ok {
			stats.Deadlocks = model.PerfDeadlocks{Available: true, Count: v,
				Source: "pg_stat_database",
				Note:   "Cumulative since the last statistics reset."}
		} else {
			stats.Deadlocks.Note = "Deadlock counter unavailable (pg_stat_database not readable)."
		}
		m.tables, _ = scalarQuery(ctx, db, `SELECT count(*) FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = $1 AND c.relkind IN ('r','p')`, schema)
		m.tablesNoPK, _ = scalarQuery(ctx, db, `SELECT count(*) FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = $1 AND c.relkind IN ('r','p')
			AND NOT EXISTS (SELECT 1 FROM pg_constraint k
				WHERE k.conrelid = c.oid AND k.contype = 'p')`, schema)
		m.indexes, _ = scalarQuery(ctx, db,
			`SELECT count(*) FROM pg_stat_user_indexes WHERE schemaname = $1`, schema)
		m.unusedIndexes, _ = scalarQuery(ctx, db, `
			SELECT count(*) FROM pg_stat_user_indexes u
			JOIN pg_index i ON i.indexrelid = u.indexrelid
			WHERE u.schemaname = $1 AND u.idx_scan = 0
				AND NOT i.indisunique AND NOT i.indisprimary`, schema)
		fks := foreignKeys(ctx, db, `
			SELECT src.relname,
				(SELECT attname FROM pg_attribute
					WHERE attrelid = src.oid AND attnum = (k.conkey)[1]),
				tgt.relname,
				(SELECT attname FROM pg_attribute
					WHERE attrelid = tgt.oid AND attnum = (k.confkey)[1])
			FROM pg_constraint k
			JOIN pg_class src ON src.oid = k.conrelid
			JOIN pg_class tgt ON tgt.oid = k.confrelid
			JOIN pg_namespace n ON n.oid = src.relnamespace
			WHERE k.contype = 'f' AND n.nspname = $1
			ORDER BY src.relname LIMIT 200`, schema)
		measureOrphans(ctx, db, d, schema, fks, &m)
	case "mysql":
		stats.LongRunning = longQueries(ctx, db, `
			SELECT ID, USER, COALESCE(DB, ''), COALESCE(STATE, ''),
				LEFT(COALESCE(INFO, ''), 500), TIME, ''
			FROM information_schema.PROCESSLIST
			WHERE COMMAND <> 'Sleep' AND ID <> CONNECTION_ID()
				AND DB = DATABASE()
			ORDER BY TIME DESC LIMIT 20`)
		if stats.LongRunning == nil {
			stats.LongRunning = []model.PerfLongQuery{}
			note("Running queries unavailable (PROCESSLIST not readable; " +
				"seeing other sessions needs the PROCESS privilege)")
		}
		if v, ok := mysqlVariable(ctx, db, "max_connections"); ok {
			stats.Pool.ServerMaxConns = v
		}
		if v, ok := mysqlStatus(ctx, db, "Innodb_deadlocks"); ok {
			stats.Deadlocks = model.PerfDeadlocks{Available: true, Count: v,
				Source: "Innodb_deadlocks status",
				Note:   "Cumulative since server start."}
		} else {
			stats.Deadlocks.Note = "Deadlock counter n/a: this server does not " +
				"expose an Innodb_deadlocks status counter to this account."
		}
		m.tables, _ = scalarQuery(ctx, db, `SELECT count(*) FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'`)
		m.tablesNoPK, _ = scalarQuery(ctx, db, `SELECT count(*) FROM information_schema.TABLES t
			WHERE t.TABLE_SCHEMA = DATABASE() AND t.TABLE_TYPE = 'BASE TABLE'
			AND NOT EXISTS (SELECT 1 FROM information_schema.STATISTICS s
				WHERE s.TABLE_SCHEMA = t.TABLE_SCHEMA
				AND s.TABLE_NAME = t.TABLE_NAME AND s.INDEX_NAME = 'PRIMARY')`)
		m.indexes, _ = scalarQuery(ctx, db, `SELECT count(*) FROM (
			SELECT DISTINCT TABLE_NAME, INDEX_NAME FROM information_schema.STATISTICS
			WHERE TABLE_SCHEMA = DATABASE()) x`)
		if v, ok := scalarQuery(ctx, db, `SELECT count(*) FROM sys.schema_unused_indexes
			WHERE object_schema = DATABASE()`); ok {
			m.unusedIndexes = v
		}
		fks := foreignKeys(ctx, db, `
			SELECT TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
			FROM information_schema.KEY_COLUMN_USAGE
			WHERE TABLE_SCHEMA = DATABASE() AND REFERENCED_TABLE_NAME IS NOT NULL
			ORDER BY TABLE_NAME LIMIT 200`)
		measureOrphans(ctx, db, d, "", fks, &m)
	case "sqlserver":
		schema := schemaOf(profile, "dbo")
		stats.LongRunning = longQueries(ctx, db, `
			SELECT CAST(r.session_id AS nvarchar(20)),
				COALESCE(s.login_name, ''), DB_NAME(r.database_id),
				r.status, LEFT(COALESCE(t.text, ''), 500),
				r.total_elapsed_time / 1000.0, COALESCE(r.wait_type, '')
			FROM sys.dm_exec_requests r
			JOIN sys.dm_exec_sessions s ON s.session_id = r.session_id
			OUTER APPLY sys.dm_exec_sql_text(r.sql_handle) t
			WHERE r.session_id <> @@SPID AND r.database_id = DB_ID()
			ORDER BY r.total_elapsed_time DESC
			OFFSET 0 ROWS FETCH NEXT 20 ROWS ONLY`)
		if stats.LongRunning == nil {
			stats.LongRunning = []model.PerfLongQuery{}
			note("Running queries unavailable (needs VIEW SERVER STATE)")
		}
		if v, ok := scalarQuery(ctx, db, `SELECT CAST(value_in_use AS bigint)
			FROM sys.configurations WHERE name = 'user connections'`); ok && v > 0 {
			stats.Pool.ServerMaxConns = v
		} else {
			stats.Pool.Note += " Server connection limit is unlimited or not readable."
		}
		if v, ok := scalarQuery(ctx, db, `SELECT CAST(cntr_value AS bigint)
			FROM sys.dm_os_performance_counters
			WHERE counter_name = 'Number of Deadlocks/sec'
				AND instance_name = '_Total'`); ok {
			stats.Deadlocks = model.PerfDeadlocks{Available: true, Count: v,
				Source: "sys.dm_os_performance_counters",
				Note:   "Cumulative since server start (despite the /sec counter name)."}
		} else {
			stats.Deadlocks.Note = "Deadlock counter unavailable (needs VIEW SERVER STATE)."
		}
		m.tables, _ = scalarQuery(ctx, db, `SELECT count(*) FROM sys.tables t
			JOIN sys.schemas s ON s.schema_id = t.schema_id WHERE s.name = @p1`, schema)
		m.tablesNoPK, _ = scalarQuery(ctx, db, `SELECT count(*) FROM sys.tables t
			JOIN sys.schemas s ON s.schema_id = t.schema_id
			WHERE s.name = @p1 AND NOT EXISTS (
				SELECT 1 FROM sys.key_constraints k
				WHERE k.parent_object_id = t.object_id AND k.type = 'PK')`, schema)
		m.indexes, _ = scalarQuery(ctx, db, `SELECT count(*) FROM sys.indexes i
			JOIN sys.tables t ON t.object_id = i.object_id
			JOIN sys.schemas s ON s.schema_id = t.schema_id
			WHERE s.name = @p1 AND i.type > 0`, schema)
		if v, ok := scalarQuery(ctx, db, `SELECT count(*) FROM sys.indexes i
			JOIN sys.tables t ON t.object_id = i.object_id
			JOIN sys.schemas s ON s.schema_id = t.schema_id
			LEFT JOIN sys.dm_db_index_usage_stats u
				ON u.object_id = i.object_id AND u.index_id = i.index_id
				AND u.database_id = DB_ID()
			WHERE s.name = @p1 AND i.type > 0
				AND i.is_primary_key = 0 AND i.is_unique = 0
				AND COALESCE(u.user_seeks + u.user_scans + u.user_lookups, 0) = 0`,
			schema); ok {
			m.unusedIndexes = v
		}
		fks := foreignKeys(ctx, db, `
			SELECT pt.name, pc.name, rt.name, rc.name
			FROM sys.foreign_key_columns fkc
			JOIN sys.tables pt ON pt.object_id = fkc.parent_object_id
			JOIN sys.schemas s ON s.schema_id = pt.schema_id
			JOIN sys.columns pc ON pc.object_id = fkc.parent_object_id
				AND pc.column_id = fkc.parent_column_id
			JOIN sys.tables rt ON rt.object_id = fkc.referenced_object_id
			JOIN sys.columns rc ON rc.object_id = fkc.referenced_object_id
				AND rc.column_id = fkc.referenced_column_id
			WHERE s.name = @p1 AND fkc.constraint_column_id = 1
			ORDER BY pt.name OFFSET 0 ROWS FETCH NEXT 200 ROWS ONLY`, schema)
		measureOrphans(ctx, db, d, schema, fks, &m)
	case "oracle":
		owner := schemaOf(profile, strings.ToUpper(profile.Username))
		stats.LongRunning = longQueries(ctx, db, `
			SELECT TO_CHAR(s.sid), s.username, '', s.status,
				SUBSTR(q.sql_text, 1, 500), s.last_call_et,
				COALESCE(s.event, '')
			FROM v$session s
			LEFT JOIN v$sql q ON q.sql_id = s.sql_id
			WHERE s.type = 'USER' AND s.status = 'ACTIVE'
				AND s.sid <> SYS_CONTEXT('USERENV', 'SID')
			ORDER BY s.last_call_et DESC
			FETCH FIRST 20 ROWS ONLY`)
		if stats.LongRunning == nil {
			stats.LongRunning = []model.PerfLongQuery{}
			note("Running queries unavailable (needs SELECT on v$session/v$sql)")
		}
		if v, ok := scalarQuery(ctx, db,
			`SELECT TO_NUMBER(value) FROM v$parameter
			 WHERE name = 'sessions'`); ok && v > 0 {
			stats.Pool.ServerMaxConns = v
		} else {
			stats.Pool.Note += " Server session limit not readable (v$parameter)."
		}
		stats.Deadlocks.Note = "Deadlock counter n/a for Oracle here " +
			"(deadlocks surface as ORA-00060 in the alert log)."
		m.tables, _ = scalarQuery(ctx, db, `SELECT count(*) FROM all_tables
			WHERE owner = :1`, owner)
		m.tablesNoPK, _ = scalarQuery(ctx, db, `SELECT count(*) FROM all_tables t
			WHERE t.owner = :1 AND NOT EXISTS (
				SELECT 1 FROM all_constraints k
				WHERE k.owner = t.owner AND k.table_name = t.table_name
					AND k.constraint_type = 'P')`, owner)
		m.indexes, _ = scalarQuery(ctx, db,
			`SELECT count(*) FROM all_indexes WHERE owner = :1`, owner)
		fks := foreignKeys(ctx, db, `
			SELECT con.table_name, cc.column_name, rcon.table_name,
				rcc.column_name
			FROM all_constraints con
			JOIN all_cons_columns cc
				ON cc.owner = con.owner
				AND cc.constraint_name = con.constraint_name
			JOIN all_constraints rcon
				ON rcon.owner = con.r_owner
				AND rcon.constraint_name = con.r_constraint_name
			JOIN all_cons_columns rcc
				ON rcc.owner = rcon.owner
				AND rcc.constraint_name = rcon.constraint_name
				AND rcc.position = cc.position
			WHERE con.owner = :1 AND con.constraint_type = 'R'
				AND cc.position = 1
			ORDER BY con.table_name
			FETCH FIRST 200 ROWS ONLY`, owner)
		measureOrphans(ctx, db, d, owner, fks, &m)
	case "sqlite":
		note("Running queries, pool limits and deadlocks are not applicable " +
			"to a local SQLite file (single-process access)")
		stats.Deadlocks.Note = "Deadlocks are n/a for a local SQLite file."
		m.tables, _ = scalarQuery(ctx, db, `SELECT count(*) FROM sqlite_master
			WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'`)
		if v, ok := scalarQuery(ctx, db, `SELECT count(*) FROM sqlite_master m
			WHERE m.type = 'table' AND m.name NOT LIKE 'sqlite\_%' ESCAPE '\'
			AND NOT EXISTS (SELECT 1 FROM pragma_table_info(m.name) WHERE pk > 0)`); ok {
			m.tablesNoPK = v
		}
		m.indexes, _ = scalarQuery(ctx, db,
			`SELECT count(*) FROM sqlite_master WHERE type = 'index'`)
		measureOrphans(ctx, db, d, "", sqliteForeignKeys(ctx, db), &m)
	default:
		note("Monitoring is not available for driver %s", d.Name())
		stats.Deadlocks.Note = "Deadlock counter n/a for this driver."
	}

	stats.Health = computeHealth(stats, m)
	FinalizeHealth(stats)
}

// longQueries runs one running-statement catalog query. Columns:
// id, user, database, state, sql, durationSec, waitEvent. Returns
// nil on error so the caller can add an honest note.
func longQueries(ctx context.Context, db *sql.DB, query string) []model.PerfLongQuery {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []model.PerfLongQuery{}
	for rows.Next() {
		var q model.PerfLongQuery
		var id, user, database, state, text, wait sql.NullString
		var duration sql.NullFloat64
		if err := rows.Scan(&id, &user, &database, &state, &text, &duration, &wait); err != nil {
			return out
		}
		q.ID, q.User, q.Database = id.String, user.String, database.String
		q.State, q.SQL, q.WaitEvent = state.String, text.String, wait.String
		if duration.Valid {
			q.DurationSec = duration.Float64
		}
		out = append(out, q)
		if len(out) >= 20 {
			break
		}
	}
	return out
}

type foreignKey struct{ table, column, refTable, refColumn string }

func foreignKeys(ctx context.Context, db *sql.DB, query string, args ...any) []foreignKey {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []foreignKey
	for rows.Next() {
		var fk foreignKey
		var a, b, c, e sql.NullString
		if err := rows.Scan(&a, &b, &c, &e); err != nil {
			return out
		}
		fk = foreignKey{a.String, b.String, c.String, e.String}
		if fk.table != "" && fk.column != "" && fk.refTable != "" && fk.refColumn != "" {
			out = append(out, fk)
		}
	}
	return out
}

// sqliteForeignKeys lists FKs via PRAGMA foreign_key_list per table
// (capped at 100 tables). FKs without an explicit referenced column
// (implicit parent PK) are skipped — they cannot be checked without
// resolving the parent key, and the health evidence says how many
// were actually checked.
func sqliteForeignKeys(ctx context.Context, db *sql.DB) []foreignKey {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY name LIMIT 100`)
	if err != nil {
		return nil
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			tables = append(tables, name)
		}
	}
	rows.Close()
	var out []foreignKey
	for _, table := range tables {
		fkRows, err := db.QueryContext(ctx,
			`PRAGMA foreign_key_list(`+drivers.SQLite{}.QuoteIdent(table)+`)`)
		if err != nil {
			continue
		}
		seen := map[int64]bool{}
		for fkRows.Next() {
			var id, seq int64
			var refTable string
			var from, to sql.NullString
			var onUpdate, onDelete, match sql.NullString
			if err := fkRows.Scan(&id, &seq, &refTable, &from, &to,
				&onUpdate, &onDelete, &match); err != nil {
				break
			}
			if seq != 0 || seen[id] || !from.Valid || !to.Valid || to.String == "" {
				continue
			}
			seen[id] = true
			out = append(out, foreignKey{table, from.String, refTable, to.String})
		}
		fkRows.Close()
	}
	return out
}

// measureOrphans counts orphan rows for up to 20 foreign keys
// (first column of each). Identifiers come from the server catalog
// and are dialect-quoted; the query is a plain SELECT count.
func measureOrphans(ctx context.Context, db *sql.DB, d drivers.Dialect,
	schema string, fks []foreignKey, m *measurements) {
	if fks == nil {
		return // catalog unreadable: fkTotal stays -1 (n/a)
	}
	m.fkTotal = int64(len(fks))
	qualify := func(table string) string {
		if schema != "" && (d.Name() == "postgres" || d.Name() == "sqlserver" ||
			d.Name() == "oracle") {
			return d.QuoteIdent(schema) + "." + d.QuoteIdent(table)
		}
		return d.QuoteIdent(table)
	}
	for i, fk := range fks {
		if i >= 20 {
			break
		}
		query := fmt.Sprintf(
			`SELECT COUNT(*) FROM %s c LEFT JOIN %s p ON c.%s = p.%s
			 WHERE c.%s IS NOT NULL AND p.%s IS NULL`,
			qualify(fk.table), qualify(fk.refTable),
			d.QuoteIdent(fk.column), d.QuoteIdent(fk.refColumn),
			d.QuoteIdent(fk.column), d.QuoteIdent(fk.refColumn))
		if v, ok := scalarQuery(ctx, db, query); ok {
			m.fkChecked++
			m.orphanRows += v
			if v > 0 {
				m.fkWithOrphans++
			}
		}
	}
}

func category(id, label string, score int, evidence []string) model.PerfHealthCategory {
	status := "na"
	switch {
	case score >= 80:
		status = "ok"
	case score >= 50:
		status = "warn"
	case score >= 0:
		status = "bad"
	}
	if evidence == nil {
		evidence = []string{}
	}
	return model.PerfHealthCategory{
		ID: id, Label: label, Status: status, Score: score, Evidence: evidence}
}

func clampScore(v float64) int {
	return int(math.Round(math.Max(0, math.Min(100, v))))
}

// computeHealth scores the connection/index/data-quality/slow
// categories from measurements; size is added by FinalizeHealth.
func computeHealth(stats *model.PerfStats, m measurements) model.PerfHealth {
	cats := []model.PerfHealthCategory{}

	// Connection.
	{
		evidence := []string{}
		score := -1
		if stats.ActiveConnections >= 0 {
			evidence = append(evidence,
				fmt.Sprintf("%d active connections", stats.ActiveConnections))
		}
		if stats.Pool.ServerMaxConns > 0 {
			evidence = append(evidence,
				fmt.Sprintf("server limit %d connections", stats.Pool.ServerMaxConns))
		}
		if stats.ActiveConnections >= 0 && stats.Pool.ServerMaxConns > 0 {
			util := float64(stats.ActiveConnections) / float64(stats.Pool.ServerMaxConns)
			evidence = append(evidence,
				fmt.Sprintf("%.0f%% of the connection limit in use", util*100))
			if util <= 0.7 {
				score = 100
			} else {
				score = clampScore(100 * (1 - util) / 0.3)
			}
		} else if stats.Driver == "sqlite" {
			evidence = append(evidence, "local file: no server connection limit")
		} else {
			evidence = append(evidence,
				"connection limit not exposed, so no score is invented")
		}
		if stats.Pool.WaitCount > 0 {
			evidence = append(evidence, fmt.Sprintf(
				"this app's pool waited %d times (%d ms total)",
				stats.Pool.WaitCount, stats.Pool.WaitDurationMs))
		}
		cats = append(cats, category("connection", "Connection", score, evidence))
	}

	// Index.
	{
		evidence := []string{}
		score := -1
		if m.tables > 0 {
			evidence = append(evidence, fmt.Sprintf(
				"%d tables, %d without a primary key", m.tables, m.tablesNoPK))
			s := 100 - 40*float64(m.tablesNoPK)/float64(m.tables)
			if m.indexes > 0 {
				evidence = append(evidence, fmt.Sprintf("%d indexes", m.indexes))
			}
			if m.unusedIndexes >= 0 && m.indexes > 0 {
				evidence = append(evidence, fmt.Sprintf(
					"%d unused non-unique indexes (usage stats)", m.unusedIndexes))
				s -= 30 * float64(m.unusedIndexes) / float64(m.indexes)
			} else {
				evidence = append(evidence,
					"index usage stats unavailable on this server, so unused indexes are not scored")
			}
			score = clampScore(s)
		} else {
			evidence = append(evidence, "no tables measured in this schema")
		}
		cats = append(cats, category("index", "Index", score, evidence))
	}

	// Data quality (orphan FK rows).
	{
		evidence := []string{}
		score := -1
		switch {
		case m.fkTotal < 0:
			evidence = append(evidence, "foreign-key catalog not readable")
		case m.fkTotal == 0:
			evidence = append(evidence,
				"no foreign keys in this schema, so orphan checks measure nothing")
		case m.fkChecked == 0:
			evidence = append(evidence, fmt.Sprintf(
				"%d foreign keys found but none could be checked", m.fkTotal))
		default:
			evidence = append(evidence, fmt.Sprintf(
				"%d orphan rows across %d of %d foreign keys checked (cap 20, first column each)",
				m.orphanRows, m.fkChecked, m.fkTotal))
			if m.orphanRows == 0 {
				score = 100
			} else {
				deduction := 10*float64(m.fkWithOrphans) +
					math.Min(50, float64(m.orphanRows))
				score = clampScore(100 - deduction)
			}
		}
		cats = append(cats, category("dataQuality", "Data quality", score, evidence))
	}

	// Slow queries + currently long-running.
	{
		evidence := []string{}
		score := -1
		over := 0
		for _, q := range stats.LongRunning {
			if q.DurationSec >= float64(stats.LongQueryThresholdSec) {
				over++
			}
		}
		if len(stats.SlowQueries) > 0 {
			worst := stats.SlowQueries[0]
			for _, q := range stats.SlowQueries {
				if q.AvgMs > worst.AvgMs {
					worst = q
				}
			}
			evidence = append(evidence, fmt.Sprintf(
				"worst average %.0f ms over %d calls (%s)",
				worst.AvgMs, worst.Calls, worst.Source))
			switch {
			case worst.AvgMs <= 100:
				score = 100
			case worst.AvgMs <= 500:
				score = 80
			case worst.AvgMs <= 1000:
				score = 60
			case worst.AvgMs <= 5000:
				score = 40
			default:
				score = 20
			}
		}
		if over > 0 {
			evidence = append(evidence, fmt.Sprintf(
				"%d queries currently running past the %ds threshold",
				over, stats.LongQueryThresholdSec))
			if score < 0 {
				score = 100
			}
			score = clampScore(float64(score) - math.Min(30, 10*float64(over)))
		} else if stats.Driver != "sqlite" {
			evidence = append(evidence, fmt.Sprintf(
				"no query currently running past the %ds threshold",
				stats.LongQueryThresholdSec))
		}
		if score < 0 {
			evidence = append(evidence, "no slow-query statistics available yet")
		}
		cats = append(cats, category("slow", "Slow queries", score, evidence))
	}

	// Size placeholder; FinalizeHealth fills it from snapshots.
	cats = append(cats, category("size", "Size growth", -1,
		[]string{"needs at least two stored size snapshots"}))

	return model.PerfHealth{Score: -1, Formula: HealthFormula, Categories: cats}
}

// FinalizeHealth (re)computes the size-growth category from
// stats.SizeHistory and the overall score as the mean of measured
// categories. Called by Collect and again by the app after it
// attaches/records snapshot history.
func FinalizeHealth(stats *model.PerfStats) {
	if len(stats.Health.Categories) == 0 {
		stats.Health = computeHealth(stats, measurements{tables: -1, indexes: -1, unusedIndexes: -1, fkTotal: -1})
	}
	points := []model.PerfSizePoint{}
	for _, p := range stats.SizeHistory {
		if p.DatabaseSizeBytes >= 0 {
			points = append(points, p)
		}
	}
	sizeCat := category("size", "Size growth", -1,
		[]string{"needs at least two stored size snapshots"})
	if len(points) >= 2 {
		first, last := points[0], points[len(points)-1]
		if first.DatabaseSizeBytes > 0 {
			growth := float64(last.DatabaseSizeBytes-first.DatabaseSizeBytes) /
				float64(first.DatabaseSizeBytes)
			evidence := []string{fmt.Sprintf(
				"database size %d -> %d bytes across %d snapshots (%s to %s)",
				first.DatabaseSizeBytes, last.DatabaseSizeBytes,
				len(points), first.CapturedAt, last.CapturedAt),
				fmt.Sprintf("growth %.1f%%", growth*100)}
			score := 100
			if growth > 0.10 {
				score = clampScore(100 * (1 - growth) / 0.9)
			}
			sizeCat = category("size", "Size growth", score, evidence)
		}
	} else if len(points) == 1 {
		sizeCat.Evidence = []string{
			"one size snapshot stored so far; growth needs a second one"}
	}
	for i := range stats.Health.Categories {
		if stats.Health.Categories[i].ID == "size" {
			stats.Health.Categories[i] = sizeCat
		}
	}
	sum, count := 0, 0
	for _, c := range stats.Health.Categories {
		if c.Score >= 0 {
			sum += c.Score
			count++
		}
	}
	if count == 0 {
		stats.Health.Score = -1
	} else {
		stats.Health.Score = int(math.Round(float64(sum) / float64(count)))
	}
	if stats.Health.Formula == "" {
		stats.Health.Formula = HealthFormula
	}
	// Keep evidence strings free of accidental double spaces from
	// empty interpolations.
	for i := range stats.Health.Categories {
		for j, e := range stats.Health.Categories[i].Evidence {
			stats.Health.Categories[i].Evidence[j] =
				strings.Join(strings.Fields(e), " ")
		}
	}
}
