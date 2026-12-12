package phase9

import (
	"context"
	"database/sql"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
)

func TestFormatSQL(t *testing.T) {
	in := "select id, name from users where age > 18 and city = 'select from where' order by name limit 10"
	out := FormatSQL(in)
	for _, want := range []string{"SELECT", "\nFROM users", "\nWHERE", "\n  AND", "\nORDER BY name", "\nLIMIT 10", "'select from where'"} {
		if !strings.Contains(out, want) {
			t.Fatalf("formatted missing %q:\n%s", want, out)
		}
	}
	if again := FormatSQL(out); again != out {
		t.Fatalf("format not idempotent:\n%s\n---\n%s", out, again)
	}

	join := FormatSQL("select * from a left outer join b on a.id = b.a_id -- keep me\nwhere a.x != 1")
	if !strings.Contains(join, "\nLEFT OUTER JOIN b ON") || !strings.Contains(join, "-- keep me") {
		t.Fatalf("join format:\n%s", join)
	}
	if again := FormatSQL(join); again != join {
		t.Fatalf("join format not idempotent:\n%s\n---\n%s", join, again)
	}

	fn := FormatSQL("select count(*), coalesce(name, 'x') from t group by name")
	if !strings.Contains(fn, "COUNT(*)") || !strings.Contains(fn, "\nGROUP BY name") {
		t.Fatalf("function format:\n%s", fn)
	}
}

func TestLintSQL(t *testing.T) {
	rules := func(sql string) map[string]bool {
		out := map[string]bool{}
		for _, w := range LintSQL(sql) {
			out[w.Rule] = true
		}
		return out
	}
	if r := rules("SELECT * FROM users"); !r["select-star"] || !r["select-no-limit"] {
		t.Fatalf("star/limit rules: %v", r)
	}
	if r := rules("SELECT id FROM users LIMIT 5"); len(r) != 0 {
		t.Fatalf("clean query flagged: %v", r)
	}
	if r := rules("UPDATE users SET name = 'x'"); !r["missing-where"] {
		t.Fatalf("update-no-where: %v", r)
	}
	if r := rules("DELETE FROM users WHERE id = 1"); r["missing-where"] {
		t.Fatalf("delete with where flagged: %v", r)
	}
	if r := rules("SELECT a.id FROM a JOIN b WHERE a.id = 1 LIMIT 1"); !r["join-without-on"] {
		t.Fatalf("join-no-on: %v", r)
	}
	if r := rules("SELECT a.id FROM a CROSS JOIN b LIMIT 1"); r["join-without-on"] {
		t.Fatalf("cross join flagged: %v", r)
	}
	if r := rules("SELECT id FROM users WHERE name LIKE '%ark%' LIMIT 1"); !r["like-leading-wildcard"] {
		t.Fatalf("like wildcard: %v", r)
	}
	if r := rules("SELECT id FROM users WHERE name LIKE 'ark%' LIMIT 1"); r["like-leading-wildcard"] {
		t.Fatalf("prefix like flagged: %v", r)
	}
	if r := rules("SELECT id FROM users WHERE id != 1 AND '5' = 5 LIMIT 1"); !r["not-equal-operator"] || !r["implicit-cast"] {
		t.Fatalf("!=/cast rules: %v", r)
	}
	// String contents never trigger rules.
	if r := rules("SELECT id FROM t WHERE note = 'delete from x where y like ''%z''' LIMIT 1"); len(r) != 0 {
		t.Fatalf("string contents flagged: %v", r)
	}
	// COUNT(*) is not SELECT *.
	if r := rules("SELECT COUNT(*) FROM t LIMIT 1"); r["select-star"] {
		t.Fatalf("count(*) flagged: %v", r)
	}
}

func TestParseGeometry(t *testing.T) {
	pt, err := ParseGeometry("POINT(96.17 16.84)")
	if err != nil || pt.Type != "Point" || pt.Rings[0][0].X != 96.17 {
		t.Fatalf("point: %+v %v", pt, err)
	}
	poly, err := ParseGeometry("SRID=4326;POLYGON((0 0, 1 0, 1 1, 0 0), (0.2 0.2, 0.3 0.2, 0.2 0.2))")
	if err != nil || len(poly.Rings) != 2 || len(poly.Rings[0]) != 4 {
		t.Fatalf("polygon: %+v %v", poly, err)
	}
	mp, err := ParseGeometry("MULTIPOINT((1 2), (3 4))")
	if err != nil || mp.Parts != 2 {
		t.Fatalf("multipoint: %+v %v", mp, err)
	}
	mp2, err := ParseGeometry("MULTIPOINT(1 2, 3 4)")
	if err != nil || mp2.Parts != 2 {
		t.Fatalf("multipoint bare: %+v %v", mp2, err)
	}
	z, err := ParseGeometry("POINT Z (1 2 3)")
	if err != nil || z.Rings[0][0].Y != 2 {
		t.Fatalf("point z: %+v %v", z, err)
	}
	gj, err := ParseGeometry(`{"type":"LineString","coordinates":[[0,0],[1,1],[2,0]]}`)
	if err != nil || gj.Type != "LineString" || len(gj.Rings[0]) != 3 {
		t.Fatalf("geojson: %+v %v", gj, err)
	}
	feat, err := ParseGeometry(`{"type":"Feature","geometry":{"type":"Point","coordinates":[5,6]},"properties":{}}`)
	if err != nil || feat.Rings[0][0].X != 5 {
		t.Fatalf("geojson feature: %+v %v", feat, err)
	}
	if _, err := ParseGeometry("CIRCLE(1 2, 3)"); err == nil {
		t.Fatal("unsupported geometry accepted")
	}
	if _, err := ParseGeometry("POINT(1)"); err == nil {
		t.Fatal("1-ordinate point accepted")
	}
	bb, ok := GeometryBBox([]model.GeoGeometry{pt, poly})
	if !ok || bb.MaxX != 96.17 || bb.MinY != 0 {
		t.Fatalf("bbox: %+v %v", bb, ok)
	}
}

func TestVectorMath(t *testing.T) {
	v, err := ParseVector("[1, 2.5, -3]")
	if err != nil || len(v) != 3 || v[1] != 2.5 {
		t.Fatalf("parse: %v %v", v, err)
	}
	if _, err := ParseVector("[1, x]"); err == nil {
		t.Fatal("bad vector accepted")
	}
	cos, err := CosineDistance([]float64{1, 0}, []float64{1, 0})
	if err != nil || cos != 0 {
		t.Fatalf("cosine same: %v %v", cos, err)
	}
	cos, _ = CosineDistance([]float64{1, 0}, []float64{0, 1})
	if math.Abs(cos-1) > 1e-9 {
		t.Fatalf("cosine orthogonal: %v", cos)
	}
	l2, err := L2Distance([]float64{0, 0}, []float64{3, 4})
	if err != nil || l2 != 5 {
		t.Fatalf("l2: %v %v", l2, err)
	}
	if _, err := CosineDistance([]float64{1}, []float64{1, 2}); err == nil {
		t.Fatal("dimension mismatch accepted")
	}
}

func TestNotebookRoundTrip(t *testing.T) {
	dir := t.TempDir()
	nb := model.Notebook{Title: "Sales <report>", Cells: []model.NotebookCell{
		{ID: "intro", Kind: "markdown", Source: "# Hello\n\nNotes & <stuff>"},
		{ID: "q1", Kind: "sql", Source: "SELECT 1"},
		{ID: "c1", Kind: "chart", Source: "SELECT 'a', 2", ChartType: "pie"},
	}}
	path, err := SaveNotebookFile(filepath.Join(dir, "sales"), nb)
	if err != nil || !strings.HasSuffix(path, ".dbqnb") {
		t.Fatalf("save: %s %v", path, err)
	}
	loaded, err := LoadNotebookFile(path)
	if err != nil || loaded.Title != nb.Title || len(loaded.Cells) != 3 || loaded.Version != 1 {
		t.Fatalf("load: %+v %v", loaded, err)
	}
	htmlOut, err := ExportNotebookHTML(loaded, []model.NotebookCellResult{
		{CellID: "q1", Columns: []string{"n"}, Rows: [][]model.Cell{{{Kind: "int", Value: "1"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(htmlOut, "<stuff>") || !strings.Contains(htmlOut, "&lt;stuff&gt;") ||
		!strings.Contains(htmlOut, "<td>1</td>") || !strings.Contains(htmlOut, "Chart: pie") {
		t.Fatalf("notebook html:\n%s", htmlOut)
	}
	if _, err := ValidateNotebook(model.Notebook{Cells: []model.NotebookCell{
		{ID: "x", Kind: "video"},
	}}); err == nil {
		t.Fatal("bad cell kind accepted")
	}
	if _, err := ValidateNotebook(model.Notebook{Cells: []model.NotebookCell{
		{ID: "x", Kind: "sql"}, {ID: "x", Kind: "sql"},
	}}); err == nil {
		t.Fatal("duplicate cell id accepted")
	}
}

func TestSchemaDoc(t *testing.T) {
	details := []model.TableDetail{{
		Table: model.TableInfo{Name: "users<script>", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", Type: "INTEGER", NotNull: true, PK: true},
			{Name: "email", Type: "TEXT", HasDefault: true, DefaultValue: "'a|b'"},
		},
		Indexes:     []model.IndexInfo{{Name: "ix_email", Unique: true, Columns: []string{"email"}}},
		ForeignKeys: []model.FKInfo{{FromColumn: "org_id", ToTable: "orgs", ToColumn: "id", OnDelete: "CASCADE"}},
	}}
	md, err := GenerateSchemaDoc("Shop", details, "md", "", time.Now())
	if err != nil || !strings.Contains(md.Content, "ix_email") ||
		!strings.Contains(md.Content, "orgs.id") || !strings.Contains(md.Content, `'a\|b'`) {
		t.Fatalf("md doc:\n%s %v", md.Content, err)
	}
	htmlDoc, err := GenerateSchemaDoc("Shop", details, "html", "<svg></svg>", time.Now())
	if err != nil || strings.Contains(htmlDoc.Content, "users<script>") ||
		!strings.Contains(htmlDoc.Content, "users&lt;script&gt;") ||
		!strings.Contains(htmlDoc.Content, "<svg></svg>") {
		t.Fatalf("html doc:\n%s %v", htmlDoc.Content, err)
	}
	if _, err := GenerateSchemaDoc("Shop", details, "pdf", "", time.Now()); err == nil {
		t.Fatal("bad format accepted")
	}
}

// phase9Fixture builds a temp SQLite DB with quality/search/geo/vector data.
func phase9Fixture(t *testing.T) (*sql.DB, drivers.Dialect, *schema.Service) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	stmts := []string{
		`CREATE TABLE orgs (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT,
			phone TEXT, org_id INTEGER REFERENCES orgs(id), loc TEXT, embedding TEXT)`,
		`CREATE VIEW user_names AS SELECT id, name FROM users`,
		`INSERT INTO orgs VALUES (1, 'Acme'), (2, 'Globex')`,
		`INSERT INTO users VALUES
			(1, 'Arkar', 'arkar@example.com', '09 1234567', 1, 'POINT(96.17 16.84)', '[1, 0, 0]'),
			(2, 'Thiri', 'not-an-email', 'abc', 2, 'POINT(95.0 17.0)', '[0.9, 0.1, 0]'),
			(3, 'Arkar Clone', '', NULL, 99, 'not geometry', '[0, 1, 0]'),
			(4, NULL, NULL, NULL, NULL, NULL, 'junk'),
			(5, 'Dup', 'dup@example.com', '0912345678', 1, NULL, NULL),
			(6, 'Dup', 'dup@example.com', '0912345678', 1, NULL, NULL)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	d := drivers.SQLite{}
	return db, d, schema.New(d, db)
}

func TestGlobalSearchSQLite(t *testing.T) {
	db, d, svc := phase9Fixture(t)
	res, err := GlobalSearch(context.Background(), db, d, svc, "arkar", 20)
	if err != nil {
		t.Fatal(err)
	}
	// users.name x2 + users.email x1; view skipped.
	if res.TotalHits != 3 || res.TablesScanned != 2 || res.TablesSkipped != 1 {
		t.Fatalf("search: %+v", res)
	}
	found := false
	for _, group := range res.Tables {
		for _, hit := range group.Hits {
			if hit.Table == "users" && hit.Column == "name" &&
				len(hit.RowKey) == 1 && hit.RowKey[0].Value.Value == "1" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("row key hit missing: %+v", res.Tables)
	}
	// LIKE wildcards in the term are literal.
	res, err = GlobalSearch(context.Background(), db, d, svc, "%", 20)
	if err != nil || res.TotalHits != 0 {
		t.Fatalf("wildcard term: %+v %v", res, err)
	}
	if _, err := GlobalSearch(context.Background(), db, d, svc, "  ", 20); err == nil {
		t.Fatal("empty term accepted")
	}
}

func TestQualityChecksSQLite(t *testing.T) {
	db, d, svc := phase9Fixture(t)
	detail, err := svc.Describe(context.Background(), "users")
	if err != nil {
		t.Fatal(err)
	}
	report, err := RunQualityChecks(context.Background(), db, d, detail)
	if err != nil {
		t.Fatal(err)
	}
	if report.RowCount != 6 {
		t.Fatalf("row count: %+v", report)
	}
	byCol := map[string]model.QualityColumn{}
	for _, c := range report.Columns {
		byCol[c.Column] = c
	}
	if byCol["name"].NullCount != 1 {
		t.Fatalf("name nulls: %+v", byCol["name"])
	}
	if byCol["email"].EmptyCount != 1 || byCol["email"].InvalidCount != 1 ||
		byCol["email"].SampledCount != 4 {
		t.Fatalf("email quality: %+v", byCol["email"])
	}
	if byCol["phone"].InvalidCount != 1 {
		t.Fatalf("phone quality: %+v", byCol["phone"])
	}
	if len(report.Orphans) != 1 || report.Orphans[0].Orphans != 1 || report.Orphans[0].Checked != 5 {
		t.Fatalf("orphans: %+v", report.Orphans)
	}
	// Rows 5 and 6 repeat on all non-key columns.
	if report.DuplicateGroups != 1 || report.DuplicateRows != 1 {
		t.Fatalf("duplicates: %+v", report)
	}
	csvText, err := QualityReportText(report, "csv")
	if err != nil || !strings.Contains(csvText, "email") {
		t.Fatalf("csv: %s %v", csvText, err)
	}
	jsonText, err := QualityReportText(report, "json")
	if err != nil || !strings.Contains(jsonText, `"duplicateGroups": 1`) {
		t.Fatalf("json: %s %v", jsonText, err)
	}
}

func TestGeoAndVectorSQLite(t *testing.T) {
	db, d, svc := phase9Fixture(t)
	detail, err := svc.Describe(context.Background(), "users")
	if err != nil {
		t.Fatal(err)
	}
	preview, err := GetGeoPreview(context.Background(), db, d, detail, "loc", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Rows) != 2 || preview.Skipped != 1 || preview.BBox == nil ||
		preview.BBox.MaxX != 96.17 {
		t.Fatalf("geo preview: %+v", preview)
	}

	res, err := VectorSimilarity(context.Background(), db, d, detail, model.VectorSimilarityRequest{
		Table: "users", Column: "embedding", QueryVector: "[1,0,0]", Metric: "cosine", Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 2 || res.Matches[0].RowKey[0].Value.Value != "1" ||
		res.Matches[0].Distance != 0 || res.Skipped != 1 {
		t.Fatalf("vector: %+v", res)
	}
	// Reference-row form.
	res, err = VectorSimilarity(context.Background(), db, d, detail, model.VectorSimilarityRequest{
		Table: "users", Column: "embedding", Metric: "l2", Limit: 1,
		ReferenceKey: []model.KeyValue{{Column: "id", Value: model.CellValue{Value: "3"}}},
	})
	if err != nil || len(res.Matches) != 1 || res.Matches[0].RowKey[0].Value.Value != "3" {
		t.Fatalf("vector reference: %+v %v", res, err)
	}
}

func TestGitSyncLocalBare(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	bare := filepath.Join(root, "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("bare init: %s %v", out, err)
	}
	dir := filepath.Join(root, "sync")
	if _, err := GitSyncInit(dir, bare); err != nil {
		t.Fatal(err)
	}
	queries := []model.SavedQuery{
		{Name: "Daily Sales", SQL: "SELECT 1", Pinned: true},
		{Name: "daily sales", SQL: "SELECT 2"},
	}
	exported, err := ExportSavedQueriesToDir(dir, queries)
	if err != nil || exported.Count != 2 {
		t.Fatalf("export: %+v %v", exported, err)
	}
	// A foreign .sql file must survive re-export; stale ours is removed.
	foreign := filepath.Join(dir, "mine.sql")
	if err := os.WriteFile(foreign, []byte("SELECT 9;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ExportSavedQueriesToDir(dir, queries[:1]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatal("foreign file removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "daily-sales-2.sql")); !os.IsNotExist(err) {
		t.Fatal("stale export not removed")
	}
	// Restore both for the round trip, then push/pull via a clone.
	if _, err := ExportSavedQueriesToDir(dir, queries); err != nil {
		t.Fatal(err)
	}
	pushed, err := GitSyncPush(dir, "initial sync")
	if err != nil || !pushed.OK {
		t.Fatalf("push: %+v %v", pushed, err)
	}
	status, err := GitSyncStatus(dir)
	if err != nil || !status.IsRepo || status.Dirty || status.Branch != "main" {
		t.Fatalf("status: %+v %v", status, err)
	}
	clone := filepath.Join(root, "clone")
	if out, err := exec.Command("git", "clone", bare, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %s %v", out, err)
	}
	imported, files, err := ImportSavedQueriesFromDir(clone)
	if err != nil || len(imported) != 3 || len(files) != 3 { // 2 ours + foreign mine.sql
		t.Fatalf("import: %+v %v %v", imported, files, err)
	}
	var pinned *model.SavedQuery
	for i := range imported {
		if imported[i].Name == "Daily Sales" {
			pinned = &imported[i]
		}
	}
	if pinned == nil || !pinned.Pinned || pinned.SQL != "SELECT 1" {
		t.Fatalf("imported pinned: %+v", pinned)
	}
	// Pull on the clone is a no-op fast-forward; dirty tree blocks it.
	if _, err := GitSyncPull(clone); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "daily-sales.sql"), []byte("SELECT 3;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := GitSyncPull(clone); err == nil {
		t.Fatal("dirty pull accepted")
	}
}
