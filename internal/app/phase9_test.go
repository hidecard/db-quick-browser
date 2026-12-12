package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestAppPhase9Bindings(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)

	search, err := a.GlobalSearch(model.GlobalSearchRequest{
		SessionID: sessionID, Term: "arkar", LimitPerTable: 20, JobID: "search-1"})
	if err != nil || search.TotalHits != 1 {
		t.Fatalf("global search: %+v %v", search, err)
	}

	report, err := a.RunQualityChecks(sessionID, "users")
	if err != nil || report.RowCount != 4 || len(report.Orphans) != 1 {
		t.Fatalf("quality: %+v %v", report, err)
	}
	csvText, err := a.ExportQualityReport(report, "csv")
	if err != nil || !strings.Contains(csvText, "users") {
		t.Fatalf("quality csv: %v", err)
	}

	doc, err := a.GenerateSchemaDoc(sessionID, "html")
	if err != nil || !strings.Contains(doc.Content, "users") ||
		!strings.Contains(doc.Content, "<svg") || doc.TableCount != 2 {
		t.Fatalf("schema doc html: %+v %v", doc.Filename, err)
	}
	md, err := a.GenerateSchemaDoc(sessionID, "md")
	if err != nil || !strings.Contains(md.Content, "## users") {
		t.Fatalf("schema doc md: %v", err)
	}

	fl, err := a.FormatAndLint("select * from users")
	if err != nil || !strings.HasPrefix(fl.Formatted, "SELECT *") || len(fl.Warnings) == 0 {
		t.Fatalf("format+lint: %+v %v", fl, err)
	}

	// Geo + vector over a purpose-built table.
	for _, stmt := range []string{
		`CREATE TABLE places (id INTEGER PRIMARY KEY, loc TEXT, embedding TEXT)`,
		`INSERT INTO places VALUES (1, 'POINT(96.17 16.84)', '[1, 0]'),
			(2, 'POINT(95 17)', '[0, 1]')`,
	} {
		if _, err := a.RunQuery(sessionID, stmt); err != nil {
			t.Fatal(err)
		}
	}
	geo, err := a.GetGeoPreview(sessionID, "places", "loc", 10)
	if err != nil || len(geo.Rows) != 2 || geo.BBox == nil {
		t.Fatalf("geo: %+v %v", geo, err)
	}
	vec, err := a.VectorSimilarity(model.VectorSimilarityRequest{
		SessionID: sessionID, Table: "places", Column: "embedding",
		QueryVector: "[1, 0]", Metric: "cosine", Limit: 1})
	if err != nil || len(vec.Matches) != 1 || vec.Matches[0].Distance != 0 {
		t.Fatalf("vector: %+v %v", vec, err)
	}

	// Notebook round trip through bindings.
	nbPath := filepath.Join(t.TempDir(), "notes")
	written, err := a.SaveNotebookFile(nbPath, model.Notebook{
		Title: "Notes",
		Cells: []model.NotebookCell{{ID: "q1", Kind: "sql", Source: "SELECT 1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := a.LoadNotebookFile(written)
	if err != nil || loaded.Title != "Notes" || len(loaded.Cells) != 1 {
		t.Fatalf("notebook load: %+v %v", loaded, err)
	}
	if _, err := a.ExportNotebookHTML(loaded, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAppPhase9GitSyncBindings(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	a := testApp(t)
	if _, err := a.SaveSavedQuery(model.SavedQuery{Name: "Daily", SQL: "SELECT 1", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "sync")
	if _, err := a.GitSyncInit(dir, ""); err != nil {
		t.Fatal(err)
	}
	exported, err := a.ExportSavedQueriesToDir(dir)
	if err != nil || exported.Count != 1 {
		t.Fatalf("export: %+v %v", exported, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "daily.sql")); err != nil {
		t.Fatal(err)
	}
	pushed, err := a.GitSyncPush(dir, "sync")
	if err != nil || !pushed.OK {
		t.Fatalf("push (local only): %+v %v", pushed, err)
	}
	// Import is an upsert by name: no duplicate after re-import.
	imported, err := a.ImportSavedQueriesFromDir(dir)
	if err != nil || imported.Count != 1 {
		t.Fatalf("import: %+v %v", imported, err)
	}
	queries, err := a.ListSavedQueries()
	if err != nil || len(queries) != 1 || !queries[0].Pinned {
		t.Fatalf("saved queries after import: %+v %v", queries, err)
	}
	status, err := a.GitSyncStatus(dir)
	if err != nil || !status.IsRepo || status.SQLFiles != 1 {
		t.Fatalf("status: %+v %v", status, err)
	}
}
