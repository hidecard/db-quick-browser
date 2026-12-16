// Package perfstats implements the performance dashboard and the
// user/grants viewer. Everything is SELECT-only catalog reads;
// each section fails independently into an honest note instead of
// failing the whole call, and unavailable numbers are -1.
package perfstats

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Collect gathers PerfStats for one live SQL session. historySlow
// is the local-history fallback the app computed; it is used when
// the server has no statement statistics (or they are unreadable).
func Collect(ctx context.Context, db *sql.DB, d drivers.Dialect,
	profile model.Profile, serverVersion string,
	historySlow []model.PerfSlowQuery, opts Options) model.PerfStats {

	stats := model.PerfStats{
		Driver: d.Name(), ServerVersion: serverVersion,
		Database: profile.Database, DatabaseSizeBytes: -1,
		TableSizes: []model.PerfTableSize{}, ActiveConnections: -1,
		UptimeSec: -1, CacheHitRatio: -1,
		SlowQueries: []model.PerfSlowQuery{}, Notes: []string{},
		LongRunning:           []model.PerfLongQuery{},
		LongQueryThresholdSec: opts.threshold(),
		SizeHistory:           []model.PerfSizePoint{},
	}
	if stats.Database == "" {
		stats.Database = profile.Path
	}
	note := func(format string, args ...any) {
		stats.Notes = append(stats.Notes, fmt.Sprintf(format, args...))
	}
	scalar := func(query string, args ...any) (int64, bool) {
		var value sql.NullInt64
		if err := db.QueryRowContext(ctx, query, args...).Scan(&value); err != nil || !value.Valid {
			return -1, false
		}
		return value.Int64, true
	}

	switch d.Name() {
	case "postgres":
		schema := profile.Schema
		if schema == "" {
			schema = "public"
		}
		if v, ok := scalar(`SELECT pg_database_size(current_database())`); ok {
			stats.DatabaseSizeBytes = v
		} else {
			note("Database size unavailable (pg_database_size failed)")
		}
		stats.TableSizes = tableSizes(ctx, db, `
			SELECT c.relname,
				CASE WHEN c.reltuples < 0 THEN -1 ELSE c.reltuples::bigint END,
				pg_total_relation_size(c.oid),
			pg_indexes_size(c.oid)
			FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = $1 AND c.relkind IN ('r', 'p')
			ORDER BY pg_total_relation_size(c.oid) DESC LIMIT 20`, schema)
		if v, ok := scalar(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database()`); ok {
			stats.ActiveConnections = v
		}
		if v, ok := scalar(`SELECT EXTRACT(EPOCH FROM
			now() - pg_postmaster_start_time())::bigint`); ok {
			stats.UptimeSec = v
		}
		var hit, read sql.NullInt64
		if err := db.QueryRowContext(ctx, `
			SELECT blks_hit, blks_read FROM pg_stat_database
			WHERE datname = current_database()`).Scan(&hit, &read); err == nil &&
			hit.Valid && read.Valid && hit.Int64+read.Int64 > 0 {
			stats.CacheHitRatio = float64(hit.Int64) / float64(hit.Int64+read.Int64)
		} else {
			note("Cache hit ratio unavailable (no block statistics yet)")
		}
		stats.SlowQueries = slowQueries(ctx, db, `
			SELECT query, calls, mean_exec_time, total_exec_time
			FROM pg_stat_statements
			ORDER BY total_exec_time DESC LIMIT 10`, "pg_stat_statements")
		if len(stats.SlowQueries) == 0 {
			note("Slow queries from local history (pg_stat_statements not installed or not readable)")
		}
	case "mysql":
		if v, ok := scalar(`SELECT COALESCE(SUM(data_length + index_length), -1)
			FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE()`); ok {
			stats.DatabaseSizeBytes = v
		} else {
			note("Database size unavailable (information_schema not readable)")
		}
		stats.TableSizes = tableSizes(ctx, db, `
			SELECT TABLE_NAME, COALESCE(TABLE_ROWS, -1),
				COALESCE(data_length + index_length, -1),
				COALESCE(index_length, -1)
			FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'
			ORDER BY data_length + index_length DESC LIMIT 20`)
		if v, ok := mysqlStatus(ctx, db, "Threads_connected"); ok {
			stats.ActiveConnections = v
		}
		if v, ok := mysqlStatus(ctx, db, "Uptime"); ok {
			stats.UptimeSec = v
		}
		requests, okReq := mysqlStatus(ctx, db, "Innodb_buffer_pool_read_requests")
		reads, okRead := mysqlStatus(ctx, db, "Innodb_buffer_pool_reads")
		if okReq && okRead && requests > 0 {
			stats.CacheHitRatio = 1 - float64(reads)/float64(requests)
		} else {
			note("Cache hit ratio unavailable (InnoDB buffer pool counters not readable)")
		}
		stats.SlowQueries = slowQueries(ctx, db, `
			SELECT DIGEST_TEXT, COUNT_STAR,
				AVG_TIMER_WAIT / 1000000000, SUM_TIMER_WAIT / 1000000000
			FROM performance_schema.events_statements_summary_by_digest
			WHERE SCHEMA_NAME = DATABASE() AND DIGEST_TEXT IS NOT NULL
			ORDER BY SUM_TIMER_WAIT DESC LIMIT 10`, "performance_schema")
		if len(stats.SlowQueries) == 0 {
			note("Slow queries from local history (performance_schema digest empty or not readable)")
		}
	case "sqlite":
		pageCount, okCount := scalar(`PRAGMA page_count`)
		pageSize, okSize := scalar(`PRAGMA page_size`)
		if okCount && okSize {
			stats.DatabaseSizeBytes = pageCount * pageSize
		}
		stats.TableSizes = tableSizes(ctx, db, `
			SELECT name, SUM(ncell), SUM(pgsize), -1 FROM dbstat
			WHERE name IN (SELECT name FROM sqlite_master WHERE type = 'table')
			GROUP BY name ORDER BY SUM(pgsize) DESC LIMIT 20`)
		// Index share from dbstat: index b-trees are named in
		// sqlite_master with their table.
		if len(stats.TableSizes) > 0 {
			if rows, err := db.QueryContext(ctx, `
				SELECT m.tbl_name, SUM(d.pgsize) FROM dbstat d
				JOIN sqlite_master m ON m.name = d.name AND m.type = 'index'
				GROUP BY m.tbl_name`); err == nil {
				byTable := map[string]int64{}
				for rows.Next() {
					var table string
					var bytes sql.NullInt64
					if rows.Scan(&table, &bytes) == nil && bytes.Valid {
						byTable[table] = bytes.Int64
					}
				}
				rows.Close()
				for i := range stats.TableSizes {
					if bytes, ok := byTable[stats.TableSizes[i].Table]; ok {
						stats.TableSizes[i].IndexBytes = bytes
					}
				}
			}
		}
		if len(stats.TableSizes) == 0 {
			stats.TableSizes = tableSizes(ctx, db, `
				SELECT name, -1, -1, -1 FROM sqlite_master
				WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
				ORDER BY name LIMIT 20`)
			note("Per-table sizes unavailable (dbstat not compiled into this SQLite build); table names only")
		}
		note("Active connections, uptime and cache hit ratio are not applicable to a local SQLite file")
	case "sqlserver":
		schema := profile.Schema
		if schema == "" {
			schema = "dbo"
		}
		if v, ok := scalar(`SELECT COALESCE(SUM(CAST(size AS bigint)) * 8192, -1)
			FROM sys.database_files`); ok {
			stats.DatabaseSizeBytes = v
		} else {
			note("Database size unavailable (sys.database_files not readable)")
		}
		// Rows and pages are aggregated in separate subqueries:
		// joining partitions to allocation_units directly would
		// multiply the row count by the number of allocation units.
		stats.TableSizes = tableSizes(ctx, db, `
			SELECT t.name, COALESCE(r.rows, -1),
				COALESCE(a.pages * 8192, -1),
				COALESCE(ix.pages * 8192, -1)
			FROM sys.tables t
			JOIN sys.schemas s ON s.schema_id = t.schema_id
			LEFT JOIN (
				SELECT object_id, SUM(rows) AS rows FROM sys.partitions
				WHERE index_id IN (0, 1) GROUP BY object_id
			) r ON r.object_id = t.object_id
			LEFT JOIN (
				SELECT p.object_id, SUM(au.total_pages) AS pages
				FROM sys.partitions p
				JOIN sys.allocation_units au ON au.container_id = p.hobt_id
				GROUP BY p.object_id
			) a ON a.object_id = t.object_id
			LEFT JOIN (
				SELECT p.object_id, SUM(au.total_pages) AS pages
				FROM sys.partitions p
				JOIN sys.allocation_units au ON au.container_id = p.hobt_id
				WHERE p.index_id > 1
				GROUP BY p.object_id
			) ix ON ix.object_id = t.object_id
			WHERE s.name = @p1
			ORDER BY a.pages DESC OFFSET 0 ROWS FETCH NEXT 20 ROWS ONLY`, schema)
		if v, ok := scalar(`SELECT COUNT(*) FROM sys.dm_exec_sessions
			WHERE is_user_process = 1`); ok {
			stats.ActiveConnections = v
		} else {
			note("Active connections unavailable (needs VIEW SERVER STATE)")
		}
		if v, ok := scalar(`SELECT DATEDIFF(SECOND, sqlserver_start_time, GETDATE())
			FROM sys.dm_os_sys_info`); ok {
			stats.UptimeSec = v
		}
		stats.CacheHitRatio = sqlServerCacheHit(ctx, db)
		if stats.CacheHitRatio < 0 {
			note("Cache hit ratio unavailable (performance counters not readable)")
		}
		stats.SlowQueries = slowQueries(ctx, db, `
			SELECT TOP 10 t.text, qs.execution_count,
				qs.total_worker_time / qs.execution_count / 1000.0,
				qs.total_worker_time / 1000.0
			FROM sys.dm_exec_query_stats qs
			CROSS APPLY sys.dm_exec_sql_text(qs.sql_handle) t
			ORDER BY qs.total_worker_time DESC`, "sys.dm_exec_query_stats")
		if len(stats.SlowQueries) == 0 {
			note("Slow queries from local history (dm_exec_query_stats empty or needs VIEW SERVER STATE)")
		}
	case "oracle":
		owner := profile.Schema
		if owner == "" {
			owner = strings.ToUpper(profile.Username)
		}
		// ALL_SEGMENTS needs a grant most app users lack;
		// USER_SEGMENTS covers the login user's own schema.
		ownSchema := owner == strings.ToUpper(profile.Username)
		if ownSchema {
			if v, ok := scalar(`SELECT COALESCE(SUM(bytes), -1)
				FROM user_segments`); ok && v >= 0 {
				stats.DatabaseSizeBytes = v
			} else {
				note("Database size unavailable (user_segments not readable)")
			}
			stats.TableSizes = tableSizes(ctx, db, `
				SELECT t.table_name, NVL(t.num_rows, -1), NVL(s.bytes, -1),
					NVL(ix.bytes, -1)
				FROM user_tables t
				LEFT JOIN (
					SELECT segment_name, SUM(bytes) AS bytes
					FROM user_segments
					WHERE segment_type LIKE 'TABLE%'
					GROUP BY segment_name
				) s ON s.segment_name = t.table_name
				LEFT JOIN (
					SELECT i.table_name, SUM(sg.bytes) AS bytes
					FROM user_indexes i
					JOIN user_segments sg ON sg.segment_name = i.index_name
					GROUP BY i.table_name
				) ix ON ix.table_name = t.table_name
				ORDER BY s.bytes DESC NULLS LAST
				FETCH FIRST 20 ROWS ONLY`)
		} else {
			if v, ok := scalar(`SELECT COALESCE(SUM(bytes), -1) FROM all_segments
				WHERE owner = :1`, owner); ok && v >= 0 {
				stats.DatabaseSizeBytes = v
			} else {
				note("Database size unavailable (all_segments not readable for this owner)")
			}
			stats.TableSizes = tableSizes(ctx, db, `
				SELECT t.table_name, NVL(t.num_rows, -1), NVL(s.bytes, -1),
					NVL(ix.bytes, -1)
				FROM all_tables t
				LEFT JOIN (
					SELECT segment_name, SUM(bytes) AS bytes FROM all_segments
					WHERE owner = :1 AND segment_type LIKE 'TABLE%'
					GROUP BY segment_name
				) s ON s.segment_name = t.table_name
				LEFT JOIN (
					SELECT i.table_name, SUM(sg.bytes) AS bytes
					FROM all_indexes i
					JOIN all_segments sg ON sg.segment_name = i.index_name
						AND sg.owner = i.owner
					WHERE i.owner = :1
					GROUP BY i.table_name
				) ix ON ix.table_name = t.table_name
				WHERE t.owner = :1
				ORDER BY s.bytes DESC NULLS LAST
				FETCH FIRST 20 ROWS ONLY`, owner)
		}
		if v, ok := scalar(`SELECT COUNT(*) FROM v$session
			WHERE type = 'USER'`); ok {
			stats.ActiveConnections = v
		} else {
			note("Active connections unavailable (needs SELECT on v$session)")
		}
		if v, ok := scalar(`SELECT CAST((SYSDATE - startup_time) * 86400 AS NUMBER(19))
			FROM v$instance`); ok {
			stats.UptimeSec = v
		}
		note("Cache hit ratio and slow queries are not collected for Oracle here; slow queries come from local history")
	default:
		note("Performance stats are not available for driver %s", d.Name())
	}

	if len(stats.SlowQueries) == 0 && len(historySlow) > 0 {
		stats.SlowQueries = historySlow
	}
	if len(stats.TableSizes) == 0 && d.Name() != "sqlite" {
		note("Table sizes unavailable or the database has no tables")
	}
	collectMonitoring(ctx, db, d, profile, &stats, note)
	return stats
}

func tableSizes(ctx context.Context, db *sql.DB, query string, args ...any) []model.PerfTableSize {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return []model.PerfTableSize{}
	}
	defer rows.Close()
	sizes := []model.PerfTableSize{}
	for rows.Next() {
		var size model.PerfTableSize
		var rowCount, sizeBytes, indexBytes sql.NullInt64
		if err := rows.Scan(&size.Table, &rowCount, &sizeBytes, &indexBytes); err != nil {
			return sizes
		}
		size.Rows, size.SizeBytes, size.IndexBytes = -1, -1, -1
		if rowCount.Valid {
			size.Rows = rowCount.Int64
		}
		if sizeBytes.Valid {
			size.SizeBytes = sizeBytes.Int64
		}
		if indexBytes.Valid {
			size.IndexBytes = indexBytes.Int64
		}
		sizes = append(sizes, size)
		if len(sizes) >= 20 {
			break
		}
	}
	return sizes
}

func slowQueries(ctx context.Context, db *sql.DB, query, source string) []model.PerfSlowQuery {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil
	}
	defer rows.Close()
	slow := []model.PerfSlowQuery{}
	for rows.Next() {
		var entry model.PerfSlowQuery
		var text sql.NullString
		var calls sql.NullInt64
		var avgMs, totalMs sql.NullFloat64
		if err := rows.Scan(&text, &calls, &avgMs, &totalMs); err != nil {
			return slow
		}
		entry.SQL = truncateSQL(text.String)
		entry.Calls = -1
		if calls.Valid {
			entry.Calls = calls.Int64
		}
		entry.AvgMs = avgMs.Float64
		entry.TotalMs = totalMs.Float64
		entry.Source = source
		slow = append(slow, entry)
		if len(slow) >= 10 {
			break
		}
	}
	return slow
}

func truncateSQL(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > 300 {
		return string(runes[:300]) + "…"
	}
	return text
}

func mysqlStatus(ctx context.Context, db *sql.DB, name string) (int64, bool) {
	return mysqlShow(ctx, db, "GLOBAL STATUS", name)
}

func mysqlVariable(ctx context.Context, db *sql.DB, name string) (int64, bool) {
	return mysqlShow(ctx, db, "GLOBAL VARIABLES", name)
}

func mysqlShow(ctx context.Context, db *sql.DB, kind, name string) (int64, bool) {
	// kind/name are always our own constants, never user input;
	// SHOW ... LIKE with a bound parameter is not preparable on
	// all MySQL versions.
	query := "SHOW " + kind + " LIKE '" + name + "'"
	var varName string
	var value sql.NullInt64
	err := db.QueryRowContext(ctx, query).Scan(&varName, &value)
	if err != nil || !value.Valid {
		// SHOW STATUS values can arrive as strings on some drivers.
		var text sql.NullString
		if err := db.QueryRowContext(ctx, query).Scan(&varName, &text); err != nil || !text.Valid {
			return -1, false
		}
		var parsed int64
		if _, err := fmt.Sscan(text.String, &parsed); err != nil {
			return -1, false
		}
		return parsed, true
	}
	return value.Int64, true
}

func sqlServerCacheHit(ctx context.Context, db *sql.DB) float64 {
	var ratio, base sql.NullFloat64
	err := db.QueryRowContext(ctx, `
		SELECT
			(SELECT cntr_value FROM sys.dm_os_performance_counters
				WHERE counter_name = 'Buffer cache hit ratio'
				AND object_name LIKE '%Buffer Manager%'),
			(SELECT cntr_value FROM sys.dm_os_performance_counters
				WHERE counter_name = 'Buffer cache hit ratio base'
				AND object_name LIKE '%Buffer Manager%')`).Scan(&ratio, &base)
	if err != nil || !ratio.Valid || !base.Valid || base.Float64 <= 0 {
		return -1
	}
	return ratio.Float64 / base.Float64
}

// HistorySlow builds the local-history slow-query fallback: the
// slowest distinct successful statements, newest data first.
func HistorySlow(entries []model.HistoryEntry) []model.PerfSlowQuery {
	seen := map[string]bool{}
	slow := []model.PerfSlowQuery{}
	sorted := append([]model.HistoryEntry{}, entries...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].DurationMs > sorted[j].DurationMs
	})
	for _, entry := range sorted {
		if !entry.Success || entry.DurationMs <= 0 {
			continue
		}
		key := truncateSQL(entry.SQL)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		slow = append(slow, model.PerfSlowQuery{
			SQL: key, Calls: -1,
			AvgMs: float64(entry.DurationMs), TotalMs: float64(entry.DurationMs),
			Source: "local history",
		})
		if len(slow) >= 10 {
			break
		}
	}
	return slow
}

// --- Users & grants ---

const (
	maxUsers      = 200
	maxGrantsPer  = 50
	maxGrantUsers = 50 // MySQL SHOW GRANTS is one query per user
)

// UsersGrants lists database users/roles and grant summaries.
func UsersGrants(ctx context.Context, db *sql.DB, d drivers.Dialect) model.UsersGrantsResult {
	result := model.UsersGrantsResult{
		Supported: true, Driver: d.Name(), Users: []model.UserGrants{},
	}
	switch d.Name() {
	case "sqlite":
		result.Supported = false
		result.Note = "SQLite files have no users or grants — file permissions are the access control"
	case "postgres":
		usersGrantsPostgres(ctx, db, &result)
	case "mysql":
		usersGrantsMySQL(ctx, db, &result)
	case "sqlserver":
		usersGrantsSQLServer(ctx, db, &result)
	case "oracle":
		usersGrantsOracle(ctx, db, &result)
	default:
		result.Supported = false
		result.Note = "User/grants viewer is not available for driver " + d.Name()
	}
	for i := range result.Users {
		if result.Users[i].Roles == nil {
			result.Users[i].Roles = []string{}
		}
		if result.Users[i].Grants == nil {
			result.Users[i].Grants = []string{}
		}
		if len(result.Users[i].Grants) > maxGrantsPer {
			result.Users[i].Grants = result.Users[i].Grants[:maxGrantsPer]
		}
	}
	return result
}

func usersGrantsPostgres(ctx context.Context, db *sql.DB, result *model.UsersGrantsResult) {
	rows, err := db.QueryContext(ctx, `
		SELECT rolname, rolsuper, rolcanlogin, rolcreaterole, rolcreatedb
		FROM pg_roles ORDER BY rolname LIMIT 200`)
	if err != nil {
		result.Note = "Could not read pg_roles: " + err.Error()
		return
	}
	byName := map[string]*model.UserGrants{}
	for rows.Next() {
		var user model.UserGrants
		var super, login, createRole, createDB bool
		if err := rows.Scan(&user.Name, &super, &login, &createRole, &createDB); err != nil {
			continue
		}
		if super {
			user.Roles = append(user.Roles, "superuser")
		}
		if login {
			user.Roles = append(user.Roles, "login")
		}
		if createRole {
			user.Roles = append(user.Roles, "createrole")
		}
		if createDB {
			user.Roles = append(user.Roles, "createdb")
		}
		result.Users = append(result.Users, user)
	}
	rows.Close()
	for i := range result.Users {
		byName[result.Users[i].Name] = &result.Users[i]
	}
	// Role memberships.
	if mrows, err := db.QueryContext(ctx, `
		SELECT member.rolname, granted.rolname
		FROM pg_auth_members m
		JOIN pg_roles member ON member.oid = m.member
		JOIN pg_roles granted ON granted.oid = m.roleid`); err == nil {
		for mrows.Next() {
			var member, granted string
			if err := mrows.Scan(&member, &granted); err == nil {
				if user, ok := byName[member]; ok {
					user.Roles = append(user.Roles, "member of "+granted)
				}
			}
		}
		mrows.Close()
	}
	// Table-grant summary per grantee.
	if grows, err := db.QueryContext(ctx, `
		SELECT grantee, privilege_type, COUNT(DISTINCT table_name)
		FROM information_schema.role_table_grants
		GROUP BY grantee, privilege_type
		ORDER BY grantee, privilege_type`); err == nil {
		for grows.Next() {
			var grantee, privilege string
			var tables int64
			if err := grows.Scan(&grantee, &privilege, &tables); err == nil {
				if user, ok := byName[grantee]; ok {
					user.Grants = append(user.Grants,
						fmt.Sprintf("%s on %d table(s)", privilege, tables))
				}
			}
		}
		grows.Close()
	}
	result.Note = "Roles from pg_roles; grants summarised from information_schema.role_table_grants (table privileges only)"
}

func usersGrantsMySQL(ctx context.Context, db *sql.DB, result *model.UsersGrantsResult) {
	rows, err := db.QueryContext(ctx,
		`SELECT User, Host FROM mysql.user ORDER BY User, Host LIMIT 200`)
	if err != nil {
		result.Note = "Could not read mysql.user (needs SELECT on the mysql system database): " + err.Error()
		return
	}
	for rows.Next() {
		var user model.UserGrants
		if err := rows.Scan(&user.Name, &user.Host); err != nil {
			continue
		}
		result.Users = append(result.Users, user)
	}
	rows.Close()
	shown := 0
	for i := range result.Users {
		if shown >= maxGrantUsers {
			break
		}
		shown++
		user := &result.Users[i]
		// SHOW GRANTS takes a literal account name; escape quotes
		// by doubling (values come from mysql.user itself).
		account := "'" + strings.ReplaceAll(user.Name, "'", "''") +
			"'@'" + strings.ReplaceAll(user.Host, "'", "''") + "'"
		grows, err := db.QueryContext(ctx, "SHOW GRANTS FOR "+account)
		if err != nil {
			user.Grants = append(user.Grants, "(grants not readable: "+err.Error()+")")
			continue
		}
		for grows.Next() {
			var grant string
			if err := grows.Scan(&grant); err == nil {
				user.Grants = append(user.Grants, grant)
			}
		}
		grows.Close()
	}
	result.Note = fmt.Sprintf("Users from mysql.user; SHOW GRANTS shown for the first %d users", maxGrantUsers)
}

func usersGrantsSQLServer(ctx context.Context, db *sql.DB, result *model.UsersGrantsResult) {
	rows, err := db.QueryContext(ctx, `
		SELECT name, type_desc FROM sys.database_principals
		WHERE type IN ('S', 'U', 'G', 'R')
		ORDER BY name OFFSET 0 ROWS FETCH NEXT 200 ROWS ONLY`)
	if err != nil {
		result.Note = "Could not read sys.database_principals: " + err.Error()
		return
	}
	byName := map[string]*model.UserGrants{}
	for rows.Next() {
		var user model.UserGrants
		var typeDesc string
		if err := rows.Scan(&user.Name, &typeDesc); err != nil {
			continue
		}
		user.Roles = append(user.Roles, strings.ToLower(typeDesc))
		result.Users = append(result.Users, user)
	}
	rows.Close()
	for i := range result.Users {
		byName[result.Users[i].Name] = &result.Users[i]
	}
	if mrows, err := db.QueryContext(ctx, `
		SELECT member.name, role.name
		FROM sys.database_role_members drm
		JOIN sys.database_principals role ON role.principal_id = drm.role_principal_id
		JOIN sys.database_principals member ON member.principal_id = drm.member_principal_id`); err == nil {
		for mrows.Next() {
			var member, role string
			if err := mrows.Scan(&member, &role); err == nil {
				if user, ok := byName[member]; ok {
					user.Roles = append(user.Roles, "member of "+role)
				}
			}
		}
		mrows.Close()
	}
	if prows, err := db.QueryContext(ctx, `
		SELECT p.name, perm.state_desc, perm.permission_name,
			COALESCE(OBJECT_NAME(perm.major_id), '')
		FROM sys.database_permissions perm
		JOIN sys.database_principals p ON p.principal_id = perm.grantee_principal_id
		WHERE perm.class = 1 OR perm.major_id = 0
		ORDER BY p.name, perm.permission_name`); err == nil {
		for prows.Next() {
			var name, state, permission, object string
			if err := prows.Scan(&name, &state, &permission, &object); err == nil {
				if user, ok := byName[name]; ok && len(user.Grants) < maxGrantsPer {
					grant := state + " " + permission
					if object != "" {
						grant += " ON " + object
					}
					user.Grants = append(user.Grants, grant)
				}
			}
		}
		prows.Close()
	}
	result.Note = "Database principals and permissions from sys.database_principals / sys.database_permissions (current database only)"
}

// usersGrantsOracle lists ALL_USERS with account status; grants
// are the roles/system privileges visible in ALL_TAB_PRIVS for
// each user (capped). DBA_* views need privileges app users
// usually lack, so this is the honest ALL_* view.
func usersGrantsOracle(ctx context.Context, db *sql.DB, result *model.UsersGrantsResult) {
	rows, err := db.QueryContext(ctx, `
		SELECT username, account_status FROM all_users
		ORDER BY username FETCH FIRST 200 ROWS ONLY`)
	if err != nil {
		result.Supported = false
		result.Note = "Oracle users unavailable: " + err.Error()
		return
	}
	defer rows.Close()
	for rows.Next() {
		var name, status string
		if err := rows.Scan(&name, &status); err != nil {
			continue
		}
		result.Users = append(result.Users, model.UserGrants{
			Name: name, Roles: []string{status}, Grants: []string{},
		})
	}
	if err := rows.Err(); err != nil {
		result.Note = "Oracle users list incomplete: " + err.Error()
		return
	}
	result.Note = "Account status shown as the role; object grants from ALL_TAB_PRIVS (what this login can see, capped per user)"
	grantRows, err := db.QueryContext(ctx, `
		SELECT grantee, privilege || ' ON ' || owner || '.' || table_name
		FROM all_tab_privs
		WHERE grantee IN (SELECT username FROM all_users)
		ORDER BY grantee, privilege
		FETCH FIRST 2000 ROWS ONLY`)
	if err != nil {
		return
	}
	defer grantRows.Close()
	byName := map[string]int{}
	for i := range result.Users {
		byName[result.Users[i].Name] = i
	}
	for grantRows.Next() {
		var grantee, grant string
		if err := grantRows.Scan(&grantee, &grant); err != nil {
			continue
		}
		if i, ok := byName[grantee]; ok {
			result.Users[i].Grants = append(result.Users[i].Grants, grant)
		}
	}
}
