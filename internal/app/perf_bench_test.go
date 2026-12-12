package app

// Repeatable performance benchmarks over a seeded 200k-row SQLite
// database (Group 1 quality batch). Run with:
//
//	go test ./internal/app/ -run '^$' -bench 'BenchmarkPerf' -benchtime=1x -benchmem
//
// Grid-page benchmarks are cheap enough for the default benchtime;
// the full-scan ones (global search, CSV export, data diff) should
// use -benchtime=1x (or a small count) as shown above. Seeding
// happens once per test binary and is excluded from timing.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/phase9"
	"dbquickbrowser/internal/power"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/schema"

	_ "modernc.org/sqlite"
)

const perfRows = 200_000

var (
	perfOnce    sync.Once
	perfDB      *sql.DB
	perfDialect drivers.Dialect
	perfSchema  *schema.Service
	perfDetail  model.TableDetail
	perfErr     error
)

func perfSeed(b *testing.B) {
	b.Helper()
	perfOnce.Do(func() {
		dir, err := os.MkdirTemp("", "dbqb-perf-*")
		if err != nil {
			perfErr = err
			return
		}
		db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "perf.db")+
			"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
		if err != nil {
			perfErr = err
			return
		}
		db.SetMaxOpenConns(1)
		stmts := []string{
			`CREATE TABLE orgs (id INTEGER PRIMARY KEY, name TEXT NOT NULL, city TEXT)`,
			`CREATE TABLE bench_users (
				id INTEGER PRIMARY KEY,
				name TEXT NOT NULL,
				email TEXT,
				city TEXT,
				notes TEXT,
				amount REAL,
				created_at TEXT,
				org_id INTEGER REFERENCES orgs(id))`,
			`CREATE INDEX idx_bench_users_city ON bench_users(city)`,
		}
		for _, stmt := range stmts {
			if _, err := db.Exec(stmt); err != nil {
				perfErr = err
				return
			}
		}
		tx, err := db.Begin()
		if err != nil {
			perfErr = err
			return
		}
		orgStmt, err := tx.Prepare(`INSERT INTO orgs VALUES (?, ?, ?)`)
		if err != nil {
			perfErr = err
			return
		}
		cities := []string{"Yangon", "Mandalay", "Naypyidaw", "Bago", "Mawlamyine",
			"Taunggyi", "Pathein", "Monywa", "Sittwe", "Myitkyina"}
		for i := 1; i <= 1000; i++ {
			if _, err := orgStmt.Exec(i, fmt.Sprintf("Org %d", i), cities[i%len(cities)]); err != nil {
				perfErr = err
				return
			}
		}
		orgStmt.Close()
		userStmt, err := tx.Prepare(
			`INSERT INTO bench_users VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			perfErr = err
			return
		}
		for i := 1; i <= perfRows; i++ {
			notes := fmt.Sprintf("note %d lorem ipsum dolor sit amet", i)
			if i%50_000 == 0 {
				notes += " zzneedle"
			}
			if _, err := userStmt.Exec(i,
				fmt.Sprintf("User %d", i),
				fmt.Sprintf("user%d@example.com", i),
				cities[i%len(cities)],
				notes,
				float64(i%10000)/100.0,
				fmt.Sprintf("2026-%02d-%02d 10:00:00", i%12+1, i%28+1),
				i%1000+1); err != nil {
				perfErr = err
				return
			}
		}
		userStmt.Close()
		if err := tx.Commit(); err != nil {
			perfErr = err
			return
		}
		perfDB = db
		perfDialect = drivers.SQLite{}
		perfSchema = schema.New(perfDialect, db)
		perfDetail, perfErr = perfSchema.Describe(context.Background(), "bench_users")
	})
	if perfErr != nil {
		b.Fatal(perfErr)
	}
}

func perfSession() *session {
	return &session{db: perfDB, dialect: perfDialect, schema: perfSchema}
}

// Grid page: deep offset page (page 1000 x 100 rows) sorted by PK.
func BenchmarkPerfGridPageDeep(b *testing.B) {
	perfSeed(b)
	req := model.PageRequest{Table: "bench_users", Page: 1000, PageSize: 100}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page, err := query.FetchPage(context.Background(), perfDB, perfDialect, perfDetail, req)
		if err != nil {
			b.Fatal(err)
		}
		if len(page.Rows) != 100 {
			b.Fatalf("rows = %d", len(page.Rows))
		}
	}
}

// Grid page with a text search term (LIKE over every text column).
func BenchmarkPerfGridSearch(b *testing.B) {
	perfSeed(b)
	req := model.PageRequest{Table: "bench_users", Page: 1, PageSize: 100, Search: "zzneedle"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page, err := query.FetchPage(context.Background(), perfDB, perfDialect, perfDetail, req)
		if err != nil {
			b.Fatal(err)
		}
		if len(page.Rows) != 4 {
			b.Fatalf("rows = %d", len(page.Rows))
		}
	}
}

// Global search: rare term forces a full scan of every text column
// of every table (worst case).
func BenchmarkPerfGlobalSearch(b *testing.B) {
	perfSeed(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := phase9.GlobalSearch(context.Background(), perfDB, perfDialect,
			perfSchema, "zzneedle", 20)
		if err != nil {
			b.Fatal(err)
		}
		if res.TotalHits != 4 {
			b.Fatalf("hits = %d", res.TotalHits)
		}
	}
	b.ReportMetric(float64(perfRows)*float64(b.N)/b.Elapsed().Seconds(), "rows/s")
}

// CSV export of the whole 200k-row table through the real filtered
// export path (prepareExportSource + export stream to a file).
func BenchmarkPerfCSVExportFiltered(b *testing.B) {
	perfSeed(b)
	a := &App{sessions: map[string]*session{}, drafts: map[string]draftEntry{}}
	s := perfSession()
	dir := b.TempDir()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := model.ExportRequest{
			JobID:    fmt.Sprintf("bench-%d", i),
			Format:   "csv",
			Scope:    "filtered",
			Table:    "bench_users",
			Page:     model.PageRequest{Table: "bench_users"},
			FilePath: filepath.Join(dir, fmt.Sprintf("out-%d.csv", i)),
		}
		res, err := a.exportToPath(s, req)
		if err != nil {
			b.Fatal(err)
		}
		if res.Rows != perfRows {
			b.Fatalf("rows = %d", res.Rows)
		}
	}
	b.ReportMetric(float64(perfRows)*float64(b.N)/b.Elapsed().Seconds(), "rows/s")
}

// Data diff scan: fetch 200k rows from both sides (same DB) and diff.
func BenchmarkPerfDataDiff(b *testing.B) {
	perfSeed(b)
	s := perfSession()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srcRows, _, err := fetchRows(context.Background(), s, perfDetail, perfRows)
		if err != nil {
			b.Fatal(err)
		}
		tgtRows, _, err := fetchRows(context.Background(), s, perfDetail, perfRows)
		if err != nil {
			b.Fatal(err)
		}
		cols := commonColumns(perfDetail, perfDetail)
		res := power.DiffRows(cols, perfDetail.KeyColumns,
			projectRows(perfDetail, srcRows, cols),
			projectRows(perfDetail, tgtRows, cols), 5000)
		if res.Unchanged != perfRows {
			b.Fatalf("unchanged = %d", res.Unchanged)
		}
	}
	b.ReportMetric(float64(perfRows)*float64(b.N)/b.Elapsed().Seconds(), "rows/s")
}
