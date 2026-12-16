package query

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func fixture(t *testing.T) (*sql.DB, drivers.Dialect, model.TableDetail) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "q.db")
	d := drivers.SQLite{}
	db, err := d.Open(model.Profile{Path: path}, "")
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, phone TEXT,
			balance DECIMAL(10,2), avatar BLOB, meta TEXT)`,
		`INSERT INTO users VALUES
			(1,'Arkar','09-777',1500.50,x'010203','{"tier":"gold"}'),
			(2,'Thiri',NULL,0,NULL,NULL),
			(3,'','',99.99,NULL,'plain'),
			(4,'Zaw','09-250',1500.50,NULL,NULL),
			(5,'May','09-420',20,NULL,NULL)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	cols, err := d.ListColumns(context.Background(), db, "users")
	if err != nil {
		t.Fatal(err)
	}
	detail := model.TableDetail{
		Table:   model.TableInfo{Name: "users", Type: "table"},
		Columns: cols,
	}
	return db, d, detail
}

func TestBuildPageQueryGolden(t *testing.T) {
	_, d, detail := fixture(t)
	sqlText, args, err := BuildPageQuery(d, detail, model.PageRequest{
		Table: "users", Page: 2, PageSize: 2,
		SortColumn: "balance", SortDesc: true,
		Filters: []model.Filter{{Column: "name", Operator: "like", Value: "%a%"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT "id", "name", "phone", "balance", "avatar", "meta" FROM "users" ` +
		`WHERE "name" LIKE ? ORDER BY "balance" DESC, "id" ASC LIMIT ? OFFSET ?`
	if sqlText != want {
		t.Fatalf("sql =\n%s\nwant\n%s", sqlText, want)
	}
	if len(args) != 3 || args[0] != "%a%" || args[1] != 3 || args[2] != 2 {
		t.Fatalf("args = %v", args)
	}
}

func TestBuildPageQueryRejectsUnknownIdentifiers(t *testing.T) {
	_, d, detail := fixture(t)
	if _, _, err := BuildPageQuery(d, detail, model.PageRequest{
		Table: "users", SortColumn: `id"; DROP TABLE users; --`,
	}); err == nil {
		t.Fatal("injection sort column accepted")
	}
	if _, _, err := BuildPageQuery(d, detail, model.PageRequest{
		Table:   "users",
		Filters: []model.Filter{{Column: "nope", Operator: "eq", Value: "1"}},
	}); err == nil {
		t.Fatal("unknown filter column accepted")
	}
	if _, _, err := BuildPageQuery(d, detail, model.PageRequest{
		Table:   "users",
		Filters: []model.Filter{{Column: "name", Operator: "raw", Value: "1"}},
	}); err == nil {
		t.Fatal("unknown operator accepted")
	}
}

func TestFetchPagePaginationSortFilterSearch(t *testing.T) {
	db, d, detail := fixture(t)
	defer db.Close()
	ctx := context.Background()

	// Pagination: 5 rows, page size 2.
	p1, err := FetchPage(ctx, db, d, detail, model.PageRequest{Table: "users", Page: 1, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(p1.Rows) != 2 || !p1.HasMore || p1.Rows[0][0].Value != "1" {
		t.Fatalf("page1 = %+v", p1)
	}
	p3, err := FetchPage(ctx, db, d, detail, model.PageRequest{Table: "users", Page: 3, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(p3.Rows) != 1 || p3.HasMore {
		t.Fatalf("page3 rows=%d hasMore=%v", len(p3.Rows), p3.HasMore)
	}

	// Stable sort: balance DESC, ties broken by id ASC (1 before 4).
	sorted, err := FetchPage(ctx, db, d, detail, model.PageRequest{
		Table: "users", Page: 1, PageSize: 5, SortColumn: "balance", SortDesc: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sorted.Rows[0][0].Value != "1" || sorted.Rows[1][0].Value != "4" {
		t.Fatalf("tie-break order wrong: %v %v", sorted.Rows[0][0], sorted.Rows[1][0])
	}

	// Filter + search.
	filtered, err := FetchPage(ctx, db, d, detail, model.PageRequest{
		Table: "users", Page: 1, PageSize: 10,
		Filters: []model.Filter{{Column: "phone", Operator: "isnull"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Rows) != 1 || filtered.Rows[0][1].Value != "Thiri" {
		t.Fatalf("isnull filter = %+v", filtered.Rows)
	}
	searched, err := FetchPage(ctx, db, d, detail, model.PageRequest{
		Table: "users", Page: 1, PageSize: 10, Search: "ark",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(searched.Rows) != 1 || searched.Rows[0][1].Value != "Arkar" {
		t.Fatalf("search = %+v", searched.Rows)
	}
}

func TestTypedCells(t *testing.T) {
	db, d, detail := fixture(t)
	defer db.Close()
	page, err := FetchPage(context.Background(), db, d, detail,
		model.PageRequest{Table: "users", Page: 1, PageSize: 5})
	if err != nil {
		t.Fatal(err)
	}
	// Row 2: phone NULL vs row 3: phone empty string — must stay distinct.
	if page.Rows[1][2].Kind != "null" {
		t.Errorf("NULL cell = %+v", page.Rows[1][2])
	}
	if page.Rows[2][2].Kind != "text" || page.Rows[2][2].Value != "" {
		t.Errorf("empty-string cell = %+v", page.Rows[2][2])
	}
	// DECIMAL keeps string form; BLOB is preview-only; JSON detected.
	if page.Rows[0][3].Kind != "decimal" || page.Rows[0][3].Value != "1500.5" {
		t.Errorf("decimal cell = %+v", page.Rows[0][3])
	}
	blob := page.Rows[0][4]
	if blob.Kind != "bytes" || blob.Size != 3 || blob.Value != "" || !strings.HasPrefix(blob.Preview, "0x") {
		t.Errorf("blob cell = %+v", blob)
	}
	if page.Rows[0][5].Kind != "json" {
		t.Errorf("json cell = %+v", page.Rows[0][5])
	}
	// Long text preview truncation.
	long := ToCell(strings.Repeat("x", 500), "TEXT")
	if long.Preview == "" || len(long.Value) != 500 {
		t.Errorf("long text cell preview=%q valueLen=%d", long.Preview, len(long.Value))
	}
}

func TestRunQueryReadOnlyRejection(t *testing.T) {
	db, d, _ := fixture(t)
	defer db.Close()
	ctx := context.Background()
	for _, sqlText := range []string{
		"UPDATE users SET name='x'",
		"DELETE FROM users",
		"DROP TABLE users",
		"WITH a AS (SELECT 1) DELETE FROM users",
		"BEGIN",
	} {
		_, err := RunQuery(ctx, db, d, sqlText, true, 5*time.Second)
		if err == nil {
			t.Errorf("read-only RunQuery accepted %q", sqlText)
			continue
		}
		if ae, ok := err.(*model.AppError); !ok || ae.Code != "read_only" {
			t.Errorf("error for %q = %v, want read_only AppError", sqlText, err)
		}
	}
	// SELECT still works read-only.
	res, err := RunQuery(ctx, db, d, "SELECT COUNT(*) AS n FROM users", true, 5*time.Second)
	if err != nil || res.RowsReturned != 1 || res.Rows[0][0].Value != "5" {
		t.Fatalf("select = %+v err=%v", res, err)
	}
}

func TestRunQueryMutationAndCap(t *testing.T) {
	db, d, _ := fixture(t)
	defer db.Close()
	ctx := context.Background()
	res, err := RunQuery(ctx, db, d,
		"UPDATE users SET phone='09-000' WHERE id IN (1,2)", false, 5*time.Second)
	if err != nil || res.RowsAffected != 2 || res.Kind != "update" {
		t.Fatalf("update = %+v err=%v", res, err)
	}
	if _, err := RunQuery(ctx, db, d, "   ", false, time.Second); err == nil {
		t.Fatal("empty query accepted")
	}
	// Result cap: generate ResultCap+5 rows via recursive CTE.
	res, err = RunQuery(ctx, db, d, `
		WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < 10005)
		SELECT x FROM c`, false, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || res.RowsReturned != ResultCap {
		t.Fatalf("cap: truncated=%v rows=%d", res.Truncated, res.RowsReturned)
	}
}

func TestBuildFilteredQueryHasNoPaging(t *testing.T) {
	_, d, detail := fixture(t)
	sqlText, args, err := BuildFilteredQuery(d, detail, model.PageRequest{
		Table: "users", Page: 3, PageSize: 2, Search: "arkar",
		Filters: []model.Filter{{Column: "name", Operator: "like", Value: "%a%"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sqlText, "LIMIT") || strings.Contains(sqlText, "OFFSET") {
		t.Fatalf("filtered query must stream unpaged: %s", sqlText)
	}
	if !strings.Contains(sqlText, "ORDER BY") {
		t.Fatalf("filtered query keeps grid sort: %s", sqlText)
	}
	// Filter arg + one LIKE pattern per text column (name, phone, meta);
	// no limit/offset args.
	if len(args) != 4 {
		t.Fatalf("args = %v", args)
	}
}

// Phase 7 multi-column sort: balance DESC then name ASC breaks the
// 1500.50 tie by name (Arkar before Zaw), and unknown keys reject.
func TestFetchPageMultiSort(t *testing.T) {
	db, d, detail := fixture(t)
	defer db.Close()
	page, err := FetchPage(context.Background(), db, d, detail, model.PageRequest{
		Table: "users", Page: 1, PageSize: 5,
		Sorts: []model.SortSpec{
			{Column: "balance", Desc: true},
			{Column: "name", Desc: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Rows[0][1].Value != "Zaw" || page.Rows[1][1].Value != "Arkar" {
		t.Fatalf("multi-sort order = %v, %v; want Zaw, Arkar",
			page.Rows[0][1], page.Rows[1][1])
	}
	if _, _, err := BuildPageQuery(d, detail, model.PageRequest{
		Table: "users",
		Sorts: []model.SortSpec{{Column: `id"; DROP TABLE users; --`}},
	}); err == nil {
		t.Fatal("injection multi-sort column accepted")
	}
}
