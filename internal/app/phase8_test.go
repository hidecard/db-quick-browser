package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestAppPowerTools(t *testing.T) {
	a := testApp(t)
	src := connectSQLiteFixture(t, a, false)
	tgt := connectSQLiteFixture(t, a, false)

	// Make target differ: rename one user, delete one, add one.
	if _, err := a.RunQuery(tgt, "UPDATE users SET name='Changed' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(tgt, "DELETE FROM users WHERE id=4"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(tgt, "INSERT INTO users (id,name) VALUES (9,'Extra')"); err != nil {
		t.Fatal(err)
	}
	req := model.DataDiffRequest{SourceSession: src, SourceTable: "users", TargetSession: tgt, TargetTable: "users"}
	diff, err := a.DataDiff(req)
	if err != nil || diff.Added != 1 || diff.Removed != 1 || diff.Changed != 1 {
		t.Fatalf("diff=%+v err=%v", diff, err)
	}
	preview, err := a.PreviewDataSync(req)
	if err != nil || preview.Inserts != 1 || preview.Updates != 1 || preview.Deletes != 1 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	applied, err := a.ApplyDataSync(preview.Token)
	if err != nil || applied.Applied != 3 {
		t.Fatalf("applied=%+v err=%v", applied, err)
	}
	diff2, err := a.DataDiff(req)
	if err != nil || diff2.Added+diff2.Removed+diff2.Changed != 0 {
		t.Fatalf("after sync diff=%+v err=%v", diff2, err)
	}

	// Anonymize copy into a new table on target.
	anon := model.AnonymizeRequest{SourceSession: src, SourceTable: "users",
		TargetSession: tgt, TargetTable: "users_anon", CreateTable: true, Seed: 7}
	prev, err := a.PreviewAnonymize(anon)
	if err != nil || len(prev.After) == 0 {
		t.Fatalf("anon preview=%+v err=%v", prev, err)
	}
	res, err := a.ApplyAnonymize(anon)
	if err != nil || res.Copied != 4 {
		t.Fatalf("anon=%+v err=%v", res, err)
	}
	page, err := a.FetchPage(tgt, model.PageRequest{Table: "users_anon", Page: 1, PageSize: 10})
	if err != nil || len(page.Rows) != 4 {
		t.Fatalf("anon page=%+v err=%v", page, err)
	}
	for _, row := range page.Rows {
		if row[1].Value == "Arkar" {
			t.Fatal("name was not masked")
		}
	}

	// Migration + ERD export.
	mig, err := a.GenerateMigration(model.MigrationRequest{SessionA: src, SessionB: tgt, Format: "laravel", Name: "sync schema"})
	if err != nil || len(mig.Files) != 1 || !strings.Contains(mig.Files[0].Content, "function up") {
		t.Fatalf("migration=%+v err=%v", mig, err)
	}
	erd, err := a.ExportERD(src, true)
	if err != nil || !strings.Contains(erd.SVG, "users") {
		t.Fatalf("erd err=%v", err)
	}

	// Schedule run-now exports a real file.
	profiles, _ := a.ListProfiles()
	folder := t.TempDir()
	sc, err := a.SaveSchedule(model.ExportSchedule{Name: "nightly", ProfileID: profiles[0].ID,
		Table: "users", Format: "csv", Folder: folder, Frequency: "daily", TimeOfDay: "02:00", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	run, err := a.RunScheduleNow(sc.ID)
	if err != nil || run.Status != "ok" {
		t.Fatalf("run=%+v err=%v", run, err)
	}
	if _, err := os.Stat(run.Path); err != nil {
		t.Fatalf("export file missing: %v (%s)", err, filepath.Base(run.Path))
	}
	runs, _ := a.ListScheduleRuns(sc.ID)
	if len(runs) != 1 {
		t.Fatalf("runs=%+v", runs)
	}

	// Bookmarks + analytics.
	bm, err := a.AddBookmark(model.RowBookmark{ProfileID: profiles[0].ID, Table: "users",
		Key: []model.KeyValue{{Column: "id", Value: model.CellValue{Value: "1"}}}, Label: "first"})
	if err != nil || bm.ID == 0 {
		t.Fatalf("bookmark=%+v err=%v", bm, err)
	}
	list, _ := a.ListBookmarks(profiles[0].ID)
	if len(list) != 1 {
		t.Fatalf("bookmarks=%+v", list)
	}
	analytics, err := a.HistoryAnalytics()
	if err != nil || analytics.TotalRuns == 0 {
		t.Fatalf("analytics=%+v err=%v", analytics, err)
	}
}
