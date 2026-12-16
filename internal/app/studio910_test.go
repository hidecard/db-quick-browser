package app

// Studio Phases 9+10 app tests: pipeline save/preview/confirm-run/
// history/retry + project export, read-only target refusal, test
// suite run/report/project export, seed preview/insert confirm.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestStudio910PipelineAndSuiteFlow(t *testing.T) {
	a := testApp(t)
	profile, err := a.SaveProfile(model.Profile{
		Name: "pipe910", Driver: "sqlite",
		Path: filepath.Join(t.TempDir(), "pipe910.db"),
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := a.ConnectProfile(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE src (id INTEGER, name TEXT)`,
		`INSERT INTO src VALUES (1,' aung '),(2,'thiri')`,
		`CREATE TABLE dst (id INTEGER PRIMARY KEY, name TEXT)`,
	} {
		if _, err := a.RunQuery(session.ID, stmt); err != nil {
			t.Fatal(err)
		}
	}
	p := model.Pipeline{
		Name: "src to dst", BatchSize: 10,
		Source: model.PipelineEndpoint{Kind: "table", Table: "src", ProfileID: profile.ID, Profile: profile.Name},
		Target: model.PipelineEndpoint{Kind: "table", Table: "dst", ProfileID: profile.ID, Profile: profile.Name},
		Mappings: []model.PipelineMapping{
			{Source: "id", Target: "id", Type: "int"},
			{Source: "name", Target: "name", Transform: "trim | title"},
		},
		Cleaning: model.PipelineCleaning{Trim: true},
	}
	saved, err := a.SavePipeline(p)
	if err != nil || saved.ID == 0 {
		t.Fatalf("save pipeline = %+v err=%v", saved, err)
	}
	preview, err := a.PreviewPipeline(saved, session.ID, session.ID)
	if err != nil || preview.Valid != 2 {
		t.Fatalf("preview = %+v err=%v", preview, err)
	}
	// No confirm, no write.
	if _, err := a.RunPipeline("job1", saved, session.ID, session.ID, false); err == nil {
		t.Fatal("run without confirm must be refused")
	}
	run, err := a.RunPipeline("job1", saved, session.ID, session.ID, true)
	if err != nil || run.Status != "ok" || run.Inserted != 2 || run.ID == 0 {
		t.Fatalf("run = %+v err=%v", run, err)
	}
	runs, err := a.ListPipelineRuns(saved.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("history = %+v err=%v", runs, err)
	}
	// Project export/import round trip.
	projectDir := t.TempDir()
	path, err := a.ExportPipelineToProject(projectDir, saved)
	if err != nil || !strings.Contains(path, filepath.Join("pipelines", "src-to-dst.json")) {
		t.Fatalf("export path = %s err=%v", path, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if imported, err := a.ImportPipelineFromProject(path); err != nil || imported.Name != saved.Name {
		t.Fatalf("import = %+v err=%v", imported, err)
	}

	// Testing Studio.
	suite := model.TestSuite{Name: "dst checks", Tests: []model.TestCase{
		{Name: "dst schema", Kind: "schema", Enabled: true, Table: "dst", Columns: []string{"id", "name"}},
		{Name: "two rows", Kind: "sql", Enabled: true, SQL: "SELECT COUNT(*) = 2 FROM dst", Expect: "truthy"},
		{Name: "evil", Kind: "sql", Enabled: true, SQL: "DELETE FROM dst"},
	}, Seeds: []model.SeedProfile{{Name: "dst seed", Table: "dst", Count: 3, Seed: 7}}}
	savedSuite, err := a.SaveTestSuite(suite)
	if err != nil {
		t.Fatal(err)
	}
	report, err := a.RunTestSuite(session.ID, savedSuite)
	if err != nil || report.Passed != 2 || report.Errors != 1 {
		t.Fatalf("report = %+v err=%v", report, err)
	}
	if html, err := a.ExportTestReport(report, "html"); err != nil || !strings.Contains(html, "dst checks") {
		t.Fatalf("html report err=%v", err)
	}
	suitePath, err := a.ExportTestSuiteToProject(projectDir, savedSuite)
	if err != nil || !strings.Contains(suitePath, filepath.Join("tests", "dst-checks.json")) {
		t.Fatalf("suite export = %s err=%v", suitePath, err)
	}
	// Seed preview + confirm insert.
	seedPreview, err := a.PreviewSeed(session.ID, savedSuite.Seeds[0])
	if err != nil || len(seedPreview.Rows) == 0 {
		t.Fatalf("seed preview = %+v err=%v", seedPreview, err)
	}
	if _, err := a.InsertSeed(session.ID, savedSuite.Seeds[0], false); err == nil {
		t.Fatal("seed insert without confirm must be refused")
	}
	// dst.id is PK; fake ids may clash with 1,2 — use a fresh table.
	if _, err := a.RunQuery(session.ID, `CREATE TABLE people (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`); err != nil {
		t.Fatal(err)
	}
	result, err := a.InsertSeed(session.ID, model.SeedProfile{Name: "people", Table: "people", Count: 3, Seed: 7}, true)
	if err != nil || result.Inserted != 3 {
		t.Fatalf("seed insert = %+v err=%v", result, err)
	}
}

func TestStudio910ReadOnlyTargetRefused(t *testing.T) {
	a := testApp(t)
	path := filepath.Join(t.TempDir(), "ro910.db")
	writable, err := a.SaveProfile(model.Profile{Name: "w910", Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	ws, err := a.ConnectProfile(writable.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(ws.ID, `CREATE TABLE dst (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	ro, err := a.SaveProfile(model.Profile{Name: "ro910", Driver: "sqlite", Path: path, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	rs, err := a.ConnectProfile(ro.ID)
	if err != nil {
		t.Fatal(err)
	}
	csvPath := filepath.Join(t.TempDir(), "in.csv")
	if err := os.WriteFile(csvPath, []byte("id\n1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	p := model.Pipeline{Name: "ro pipe",
		Source:   model.PipelineEndpoint{Kind: "file", FilePath: csvPath},
		Target:   model.PipelineEndpoint{Kind: "table", Table: "dst"},
		Mappings: []model.PipelineMapping{{Source: "id", Target: "id", Type: "int"}}}
	if _, err := a.RunPipeline("job-ro", p, "", rs.ID, true); err == nil ||
		!strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only target run err = %v", err)
	}
	if _, err := a.InsertSeed(rs.ID, model.SeedProfile{Name: "s", Table: "dst", Count: 1, Seed: 1}, true); err == nil {
		t.Fatal("read-only seed insert must be refused")
	}
}
