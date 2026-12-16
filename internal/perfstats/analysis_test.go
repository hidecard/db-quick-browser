package perfstats

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestBottlenecksRankedWithEvidence(t *testing.T) {
	stats := model.PerfStats{
		Driver: "postgres", DatabaseSizeBytes: 100 << 20,
		CacheHitRatio: 0.80, ActiveConnections: 95,
		LongQueryThresholdSec: 30,
		Pool:                  model.PerfPoolStatus{ServerMaxConns: 100, WaitCount: 3, WaitDurationMs: 120},
		Deadlocks:             model.PerfDeadlocks{Available: true, Count: 2, Source: "pg_stat_database"},
		TableSizes: []model.PerfTableSize{
			{Table: "orders", Rows: 900000, SizeBytes: 80 << 20, IndexBytes: 55 << 20},
			{Table: "users", Rows: 100, SizeBytes: 1 << 20, IndexBytes: -1},
		},
		SlowQueries: []model.PerfSlowQuery{
			{SQL: "SELECT * FROM orders WHERE city = ?", Calls: 50, AvgMs: 200, TotalMs: 10000, Source: "pg_stat_statements"},
			{SQL: "SELECT 1", Calls: 5, AvgMs: 2, TotalMs: 10, Source: "pg_stat_statements"},
		},
		LongRunning: []model.PerfLongQuery{
			{ID: "42", User: "app", State: "active", DurationSec: 180, SQL: "UPDATE orders SET x = 1"},
		},
	}
	got := Bottlenecks(stats)
	if len(got) < 6 {
		t.Fatalf("bottlenecks = %d: %+v", len(got), got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Score > got[i-1].Score {
			t.Fatalf("not ranked: %v before %v", got[i-1].Title, got[i].Title)
		}
	}
	for _, b := range got {
		if b.Evidence == "" || b.Recommendation == "" {
			t.Fatalf("bottleneck without evidence/recommendation: %+v", b)
		}
		if b.SQL != "" {
			t.Fatalf("stats bottlenecks must not carry executable SQL: %+v", b)
		}
	}
	joined := ""
	for _, b := range got {
		joined += b.Kind + " "
	}
	for _, kind := range []string{"running-query", "slow-query", "cache", "connections", "deadlocks", "table-size", "index"} {
		if !strings.Contains(joined, kind) {
			t.Errorf("missing bottleneck kind %s in %s", kind, joined)
		}
	}

	// n/a values produce no findings (SQLite-shaped snapshot).
	quiet := Bottlenecks(model.PerfStats{
		Driver: "sqlite", DatabaseSizeBytes: -1, CacheHitRatio: -1,
		ActiveConnections: -1, LongQueryThresholdSec: 30,
	})
	if len(quiet) != 0 {
		t.Fatalf("n/a snapshot produced findings: %+v", quiet)
	}
}

func TestQueryStatsAndCapabilities(t *testing.T) {
	stats := QueryStats([]model.HistoryEntry{
		{SQL: "SELECT a", DurationMs: 10, Success: true},
		{SQL: "SELECT b", DurationMs: 100, Success: true},
		{SQL: "SELECT c", DurationMs: 1000, Success: true},
		{SQL: "SELECT broken", DurationMs: 5, Success: false},
	})
	if stats.Count != 4 || stats.Errors != 1 || stats.MaxMs != 1000 ||
		stats.SlowestSQL != "SELECT c" || stats.P95Ms < 100 {
		t.Fatalf("query stats = %+v", stats)
	}
	for _, driver := range []string{"postgres", "mysql", "sqlite", "sqlserver", "oracle", "redis"} {
		caps := Capabilities(driver)
		if len(caps) == 0 {
			t.Errorf("no capabilities for %s", driver)
		}
	}
	if caps := strings.Join(Capabilities("sqlite"), " "); !strings.Contains(caps, "n/a: index usage") {
		t.Errorf("sqlite subset must state index-usage n/a: %s", caps)
	}
	if caps := strings.Join(Capabilities("redis"), " "); !strings.Contains(caps, "n/a") {
		t.Errorf("NoSQL subset must state n/a: %s", caps)
	}
}

func TestAnalyzePlanSeqScanAndCopyOnlySQL(t *testing.T) {
	result := model.ExplainResult{
		Dialect: "postgres", Analyze: true,
		Root: &model.ExplainNode{
			Label: "Sort", NodeType: "Sort", Cost: 500, ActualMs: 42,
			Children: []*model.ExplainNode{
				{Label: "Seq Scan on orders", NodeType: "Seq Scan", Table: "orders",
					Cost: 480, Rows: 250000, ActualMs: 40, Warning: true,
					Detail: "filter: (city = 'Yangon')"},
				{Label: "Index Scan on users", NodeType: "Index Scan", Table: "users",
					Cost: 8, Rows: 1, ActualMs: 0.1},
			},
		},
	}
	suggestions := []model.IndexSuggestion{{
		Table: "orders", Columns: []string{"city"}, IndexName: "idx_orders_city",
		Reason: "plan scans orders filtering by city", Benefit: "likely large",
		SQL: `CREATE INDEX "idx_orders_city" ON "orders" ("city");`,
	}}
	analysis := AnalyzePlan(result, suggestions)
	if analysis.NodeCount != 3 || len(analysis.SeqScans) != 1 ||
		analysis.SeqScans[0].Table != "orders" ||
		analysis.Costliest != "Sort" || analysis.TotalActualMs != 42 {
		t.Fatalf("analysis = %+v", analysis)
	}
	foundSQL := false
	for _, b := range analysis.Bottlenecks {
		if b.SQL != "" {
			foundSQL = true
			if !strings.Contains(b.Recommendation, "never") &&
				!strings.Contains(b.Recommendation, "Copy-only") {
				t.Fatalf("index SQL must be labelled copy-only: %+v", b)
			}
		}
		if b.Kind == "seq-scan" && b.Severity != "high" {
			t.Fatalf("250k-row seq scan should be high severity: %+v", b)
		}
	}
	if !foundSQL {
		t.Fatal("suggestion SQL missing from bottlenecks")
	}
	// Tiny-table scan is low severity; text fallback detects scans.
	tiny := AnalyzePlan(model.ExplainResult{Root: &model.ExplainNode{
		Label: "Seq Scan on lookup", NodeType: "Seq Scan", Table: "lookup", Rows: 12,
	}}, nil)
	if len(tiny.SeqScans) != 1 || tiny.Bottlenecks[0].Severity != "low" {
		t.Fatalf("tiny scan = %+v", tiny)
	}
}
