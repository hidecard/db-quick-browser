package perfstats

// Performance Analyzer analysis (Phase 8): evidence-ranked
// bottlenecks from measured stats, local query-time statistics, and
// explain-plan summarising with sequential/full-scan detection.
// Recommendations only — SQL in a bottleneck is copy-only text for
// the user to review; nothing here executes DDL.

import (
	"fmt"
	"sort"
	"strings"

	"dbquickbrowser/internal/model"
)

func severity(score float64) string {
	switch {
	case score >= 70:
		return "high"
	case score >= 40:
		return "medium"
	default:
		return "low"
	}
}

func bottleneck(id, kind, title string, score float64,
	evidence, recommendation, sql, table string) model.PerfBottleneck {
	return model.PerfBottleneck{
		ID: id, Kind: kind, Title: title, Severity: severity(score),
		Score: score, Evidence: evidence,
		Recommendation: recommendation, SQL: sql, Table: table,
	}
}

// Bottlenecks ranks findings from one PerfStats snapshot. Every
// entry cites the measured numbers; areas the driver does not
// report (negative/n-a values) produce no finding, never a guess.
func Bottlenecks(stats model.PerfStats) []model.PerfBottleneck {
	out := []model.PerfBottleneck{}

	// Currently running queries over the warning threshold.
	for _, q := range stats.LongRunning {
		if q.DurationSec < float64(stats.LongQueryThresholdSec) {
			continue
		}
		score := 60 + min(35, q.DurationSec/60)
		out = append(out, bottleneck(
			"running-"+q.ID, "running-query",
			fmt.Sprintf("Query running for %ds", int64(q.DurationSec)),
			score,
			fmt.Sprintf("Running %ds (threshold %ds), user %s, state %s: %s",
				int64(q.DurationSec), stats.LongQueryThresholdSec,
				orDash(q.User), orDash(q.State), truncateSQL(q.SQL)),
			"Check whether it is blocked (wait event) or scanning; EXPLAIN it in SQL Studio before changing anything. This app never kills queries.",
			"", ""))
	}

	// Slow queries ranked by total time share.
	var totalSlow float64
	for _, q := range stats.SlowQueries {
		if q.TotalMs > 0 {
			totalSlow += q.TotalMs
		}
	}
	for i, q := range stats.SlowQueries {
		if q.TotalMs <= 0 || i >= 5 {
			continue
		}
		share := 0.0
		if totalSlow > 0 {
			share = q.TotalMs / totalSlow * 100
		}
		score := 30 + min(55, share)
		calls := "unknown calls"
		if q.Calls >= 0 {
			calls = fmt.Sprintf("%d calls", q.Calls)
		}
		out = append(out, bottleneck(
			fmt.Sprintf("slow-%d", i), "slow-query",
			fmt.Sprintf("Slow query — %.0f ms total (%.0f%% of tracked slow time)",
				q.TotalMs, share),
			score,
			fmt.Sprintf("Source %s: %s, avg %.1f ms, total %.0f ms. %s",
				q.Source, calls, q.AvgMs, q.TotalMs, truncateSQL(q.SQL)),
			"Run EXPLAIN (and EXPLAIN ANALYZE where supported) on this statement; look for sequential/full scans before adding any index.",
			"", ""))
	}

	// Cache hit ratio.
	if stats.CacheHitRatio >= 0 && stats.CacheHitRatio < 0.95 {
		score := 40 + (0.95-stats.CacheHitRatio)*200
		out = append(out, bottleneck(
			"cache", "cache", "Low cache hit ratio", min(90, score),
			fmt.Sprintf("Measured cache hit ratio %.1f%% — more than 5%% of page reads go to disk.",
				stats.CacheHitRatio*100),
			"Usually working set larger than cache, or sequential scans evicting hot pages. Fix scans first; then consider server cache sizing with your DBA.",
			"", ""))
	}

	// Connection pressure.
	if stats.ActiveConnections >= 0 && stats.Pool.ServerMaxConns > 0 {
		ratio := float64(stats.ActiveConnections) / float64(stats.Pool.ServerMaxConns)
		if ratio >= 0.8 {
			out = append(out, bottleneck(
				"connections", "connections", "Connection pool near server limit",
				50+ratio*40,
				fmt.Sprintf("%d active connections of %d server maximum (%.0f%%).",
					stats.ActiveConnections, stats.Pool.ServerMaxConns, ratio*100),
				"Look for leaked/idle sessions or raise the server limit deliberately; do not just retry harder from clients.",
				"", ""))
		}
	}
	if stats.Pool.WaitCount > 0 {
		out = append(out, bottleneck(
			"pool-waits", "connections", "This app waited for a pooled connection",
			45,
			fmt.Sprintf("Pool waited %d times, %d ms total (open %d, in use %d, idle %d).",
				stats.Pool.WaitCount, stats.Pool.WaitDurationMs,
				stats.Pool.Open, stats.Pool.InUse, stats.Pool.Idle),
			"A long query is holding connections, or the pool is too small for parallel work. Check running queries above first.",
			"", ""))
	}

	// Deadlocks.
	if stats.Deadlocks.Available && stats.Deadlocks.Count > 0 {
		out = append(out, bottleneck(
			"deadlocks", "deadlocks", "Deadlocks recorded", 65,
			fmt.Sprintf("%d deadlocks (%s).", stats.Deadlocks.Count, stats.Deadlocks.Source),
			"Make concurrent transactions touch tables/rows in a consistent order and keep them short; check the server deadlock log for the exact cycle.",
			"", ""))
	}

	// Largest table share + index-heavy tables.
	if stats.DatabaseSizeBytes > 0 && len(stats.TableSizes) > 0 {
		top := stats.TableSizes[0]
		if top.SizeBytes > 0 {
			share := float64(top.SizeBytes) / float64(stats.DatabaseSizeBytes) * 100
			if share >= 40 {
				out = append(out, bottleneck(
					"table-size-"+top.Table, "table-size",
					fmt.Sprintf("Table %s is %.0f%% of the database", top.Table, share),
					35+share/2,
					fmt.Sprintf("%s: %s of %s database, %s rows, index share %s.",
						top.Table, fmtBytes(top.SizeBytes),
						fmtBytes(stats.DatabaseSizeBytes),
						fmtRows(top.Rows), fmtBytesOrNA(top.IndexBytes)),
					"Scans and maintenance on this table dominate cost. Check its index usage (drill-down below) and whether old rows can be archived.",
					"", top.Table))
			}
		}
	}
	for _, t := range stats.TableSizes {
		if t.SizeBytes > 0 && t.IndexBytes > 0 &&
			float64(t.IndexBytes) > float64(t.SizeBytes)*0.6 {
			out = append(out, bottleneck(
				"index-heavy-"+t.Table, "index",
				fmt.Sprintf("Indexes are most of table %s", t.Table), 42,
				fmt.Sprintf("%s: indexes %s of %s total (%.0f%%).",
					t.Table, fmtBytes(t.IndexBytes), fmtBytes(t.SizeBytes),
					float64(t.IndexBytes)/float64(t.SizeBytes)*100),
				"Open the index drill-down for this table: unused/duplicate indexes cost writes and space. Dropping is your reviewed decision — nothing is dropped automatically.",
				"", t.Table))
		}
	}

	// Weak health categories (already evidence-based).
	for _, c := range stats.Health.Categories {
		if c.Score >= 0 && c.Score < 60 {
			out = append(out, bottleneck(
				"health-"+c.ID, "health",
				fmt.Sprintf("Health: %s scores %d/100", c.Label, c.Score),
				float64(100-c.Score)*0.8,
				strings.Join(c.Evidence, " "),
				"See the health card evidence; fix the measured cause, not the score.",
				"", ""))
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// QueryStats summarises local execution history.
func QueryStats(entries []model.HistoryEntry) model.PerfQueryStats {
	stats := model.PerfQueryStats{
		Source: "local history",
		Note:   "Execution times recorded by this app for queries run here; server-side statement stats (when available) are in Slow queries.",
	}
	var durations []float64
	var total float64
	for _, e := range entries {
		stats.Count++
		if !e.Success {
			stats.Errors++
			continue
		}
		if e.DurationMs <= 0 {
			continue
		}
		d := float64(e.DurationMs)
		durations = append(durations, d)
		total += d
		if d > stats.MaxMs {
			stats.MaxMs = d
			stats.SlowestSQL = truncateSQL(e.SQL)
		}
	}
	if len(durations) > 0 {
		stats.AvgMs = total / float64(len(durations))
		sort.Float64s(durations)
		idx := int(0.95 * float64(len(durations)-1))
		stats.P95Ms = durations[idx]
	}
	return stats
}

// Capabilities states the honest per-driver subset.
func Capabilities(driver string) []string {
	switch driver {
	case "postgres":
		return []string{
			"available: EXPLAIN + EXPLAIN ANALYZE (JSON plan, actual times)",
			"available: table/index sizes (pg_total_relation_size / pg_indexes_size), index scans (pg_stat_user_indexes)",
			"available: slow queries from pg_stat_statements when installed, else local history",
			"available: connections, cache hit ratio, deadlocks, running queries (pg_stat_activity)",
		}
	case "mysql":
		return []string{
			"available: EXPLAIN (JSON) and EXPLAIN ANALYZE on MySQL 8.0.18+ (tree text)",
			"available: table/index sizes (information_schema), index usage (performance_schema)",
			"available: slow queries from performance_schema digest, else local history",
			"available: connections, InnoDB cache hit ratio, running queries",
		}
	case "sqlite":
		return []string{
			"available: EXPLAIN QUERY PLAN (scan/search tree; no costs or actual times — SQLite does not report them)",
			"available: table/index sizes via dbstat when compiled in, else names only",
			"n/a: index usage statistics — SQLite does not track per-index scans",
			"n/a: connections, uptime, cache hit ratio, server slow-query log — local file; slow queries come from local history",
		}
	case "sqlserver":
		return []string{
			"available: table/index sizes (sys.partitions/allocation units), connections, cache hit ratio",
			"available: slow queries from sys.dm_exec_query_stats and index usage from sys.dm_db_index_usage_stats (both need VIEW SERVER STATE)",
			"n/a: EXPLAIN plan tree in this app — use SQL Studio query stats; plan XML parsing is not implemented",
		}
	case "oracle":
		return []string{
			"available: EXPLAIN PLAN (plan table), table/index segment sizes for your schema",
			"available: connections/uptime when v$session/v$instance are readable",
			"n/a: cache hit ratio and server slow-query stats are not collected; slow queries come from local history",
			"n/a: index usage monitoring is not read, so unused-index detection is unavailable",
		}
	default:
		return []string{
			"n/a: performance analysis is not available for driver " + driver +
				" (NoSQL browsers have their own views in Explore)",
		}
	}
}

// AnalyzePlan summarises an explain plan: node count, sequential /
// full scans, costliest node, and bottlenecks including advisor
// suggestions as copy-only SQL.
func AnalyzePlan(result model.ExplainResult,
	suggestions []model.IndexSuggestion) model.PlanAnalysis {
	analysis := model.PlanAnalysis{
		SeqScans: []model.SeqScan{}, Bottlenecks: []model.PerfBottleneck{},
		Notes: []string{},
	}
	var walk func(node *model.ExplainNode)
	walk = func(node *model.ExplainNode) {
		if node == nil {
			return
		}
		analysis.NodeCount++
		if node.Cost > analysis.MaxCost {
			analysis.MaxCost = node.Cost
			analysis.Costliest = node.Label
		}
		if IsSeqScan(node) {
			analysis.SeqScans = append(analysis.SeqScans, model.SeqScan{
				Table: node.Table, NodeType: node.NodeType,
				Rows: node.Rows, Cost: node.Cost,
				ActualMs: node.ActualMs, Detail: node.Detail,
			})
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(result.Root)
	if result.Root != nil {
		analysis.TotalActualMs = result.Root.ActualMs
	}
	if !result.Analyze {
		analysis.Notes = append(analysis.Notes,
			"Estimated plan only — costs/rows are planner estimates. Use EXPLAIN ANALYZE (PostgreSQL/MySQL) for actual times; note it executes the statement.")
	}
	for _, scan := range analysis.SeqScans {
		score := 45.0
		if scan.Rows >= 100000 {
			score = 80
		} else if scan.Rows >= 10000 {
			score = 65
		} else if scan.Rows > 0 && scan.Rows < 100 {
			score = 25 // scanning a tiny table is often the right plan
		}
		evidence := fmt.Sprintf("%s on %s", scan.NodeType, orDash(scan.Table))
		if scan.Rows > 0 {
			evidence += fmt.Sprintf(", ~%.0f rows", scan.Rows)
		}
		if scan.Cost > 0 {
			evidence += fmt.Sprintf(", cost %.2f", scan.Cost)
		}
		if scan.ActualMs > 0 {
			evidence += fmt.Sprintf(", actual %.2f ms", scan.ActualMs)
		}
		if scan.Detail != "" {
			evidence += ". " + scan.Detail
		}
		analysis.Bottlenecks = append(analysis.Bottlenecks, bottleneck(
			"seqscan-"+scan.Table, "seq-scan",
			"Sequential/full scan on "+orDash(scan.Table), score, evidence,
			"If this filter is selective and the table grows, an index on the filtered columns helps; on small tables or low-selectivity filters the scan is correct. Review any suggested SQL below — it is never run automatically.",
			"", scan.Table))
	}
	for _, s := range suggestions {
		if s.Existing {
			continue
		}
		analysis.Bottlenecks = append(analysis.Bottlenecks, bottleneck(
			"index-"+s.IndexName, "index",
			"Consider index "+s.IndexName+" on "+s.Table,
			55, s.Reason+" "+s.Benefit,
			"Copy-only recommendation: review, then run it yourself in SQL Studio (or via DDL preview) if you agree. Nothing is created automatically.",
			s.SQL, s.Table))
	}
	sort.SliceStable(analysis.Bottlenecks,
		func(i, j int) bool { return analysis.Bottlenecks[i].Score > analysis.Bottlenecks[j].Score })
	return analysis
}

// IsSeqScan reports whether a plan node is a sequential/full scan.
// Warning (set by the explain parsers) is the primary signal; the
// node type text is the fallback for parsers that do not set it.
func IsSeqScan(node *model.ExplainNode) bool {
	if node == nil {
		return false
	}
	if node.Warning {
		return true
	}
	t := strings.ToLower(node.NodeType + " " + node.Label)
	return strings.Contains(t, "seq scan") ||
		strings.Contains(t, "sequential scan") ||
		strings.Contains(t, "full table scan") ||
		strings.Contains(t, "table scan") && !strings.Contains(t, "index")
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func fmtBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func fmtBytesOrNA(n int64) string {
	if n < 0 {
		return "n/a"
	}
	return fmtBytes(n)
}

func fmtRows(n int64) string {
	if n < 0 {
		return "n/a"
	}
	return fmt.Sprintf("%d", n)
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
