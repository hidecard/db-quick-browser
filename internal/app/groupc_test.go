package app

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestSchemaSnapshotLifecycle(t *testing.T) {
	a := testApp(t)
	// Read-only session can still snapshot (metadata only).
	sess := connectSQLiteWithDDL(t, a, "snapdb", true,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT)`)
	defer a.Disconnect(sess.ID)

	before, err := a.CaptureSchemaSnapshot(sess.ID, "before")
	if err != nil {
		t.Fatal(err)
	}
	if before.Hash == "" || before.TableCount != 1 || before.ProfileName != "snapdb" {
		t.Fatalf("before = %+v", before)
	}
	// Identical schema hashes identically.
	again, err := a.CaptureSchemaSnapshot(sess.ID, "again")
	if err != nil {
		t.Fatal(err)
	}
	if again.Hash != before.Hash {
		t.Fatalf("hash drift: %s vs %s", before.Hash, again.Hash)
	}

	// A second profile with an extra table/column = the "after" schema.
	after := connectSQLiteWithDDL(t, a, "snapdb2", false,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`,
		`CREATE TABLE books (id INTEGER PRIMARY KEY)`)
	defer a.Disconnect(after.ID)
	afterMeta, err := a.CaptureSchemaSnapshot(after.ID, "after")
	if err != nil {
		t.Fatal(err)
	}
	if afterMeta.Hash == before.Hash {
		t.Fatal("changed schema kept the same hash")
	}

	// Diff A=after (desired) vs B=before (target) reuses compare.
	diff, err := a.DiffSchemaSnapshots(afterMeta.ID, before.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.TablesAdded) != 1 || diff.TablesAdded[0] != "books" ||
		len(diff.TablesChanged) != 1 || len(diff.TablesChanged[0].ColumnsAdded) != 1 {
		t.Fatalf("diff = %+v", diff)
	}
	if !strings.Contains(diff.MigrationSQL, "PREVIEW") {
		t.Fatalf("migration preview header missing:\n%s", diff.MigrationSQL)
	}

	// Migration generator reuse (goose format).
	mig, err := a.SnapshotMigration(model.SnapshotMigrationRequest{
		SourceID: afterMeta.ID, TargetID: before.ID, Format: "goose", Name: "add books",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(mig.Files) != 1 || !strings.Contains(mig.Files[0].Content, "+goose Up") {
		t.Fatalf("migration = %+v", mig)
	}

	// Export -> import round trip; hash recomputed, unlinked profile.
	exported, err := a.ExportSchemaSnapshot(afterMeta.ID)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := a.ImportSchemaSnapshotJSON(exported, 0)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Hash != afterMeta.Hash || imported.ProfileID != 0 ||
		imported.ImportedFrom != "imported" {
		t.Fatalf("imported = %+v", imported)
	}
	// Tampered hash is noted and recomputed, not trusted.
	tampered := strings.Replace(exported, afterMeta.Hash, strings.Repeat("0", 64), 1)
	reimported, err := a.ImportSchemaSnapshotJSON(tampered, 0)
	if err != nil {
		t.Fatal(err)
	}
	if reimported.Hash != afterMeta.Hash || !strings.Contains(reimported.ImportedFrom, "recomputed") {
		t.Fatalf("tampered import = %+v", reimported)
	}
	if _, err := a.ImportSchemaSnapshotJSON(`{"format":"nope"}`, 0); err == nil {
		t.Fatal("foreign JSON accepted as snapshot")
	}

	// Timeline list is newest first across profiles.
	list, err := a.ListSchemaSnapshots(0)
	if err != nil || len(list) != 5 || list[0].ID != reimported.ID {
		t.Fatalf("list = %+v err=%v", list, err)
	}
}

func TestQueryWorkspaceBindings(t *testing.T) {
	a := testApp(t)
	sess := connectSQLiteWithDDL(t, a, "wsdb", false,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, city TEXT, total REAL)`,
		`CREATE INDEX idx_orders_city ON orders(city)`)
	defer a.Disconnect(sess.ID)

	preset, err := a.SaveQueryPreset(model.QueryPreset{
		Name: "Orders by city", Bookmarked: true, Tags: []string{"sales"},
		SQL:        "SELECT * FROM orders WHERE city = :city AND total > :min_total",
		Parameters: []model.QueryParameter{{Name: "min_total", Type: "number", DefaultValue: "10"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preset.Parameters) != 2 {
		t.Fatalf("preset params = %+v", preset.Parameters)
	}
	rendered, err := a.RenderQueryPreset(model.RenderPresetRequest{
		SQL: preset.SQL, Parameters: preset.Parameters,
		Values: map[string]string{"city": "Yangon"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered.SQL, "city = 'Yangon'") ||
		!strings.Contains(rendered.SQL, "total > 10") {
		t.Fatalf("rendered = %s", rendered.SQL)
	}

	// Plan comparison: indexed lookup vs full scan.
	cmp, err := a.CompareQueryPlans(sess.ID,
		"SELECT * FROM orders WHERE city = 'Yangon'",
		"SELECT * FROM orders WHERE total > 10")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.LinesA) == 0 || len(cmp.LinesB) == 0 || cmp.Summary == "" {
		t.Fatalf("comparison = %+v", cmp)
	}

	// Execution timeline from recorded history.
	if _, err := a.RunQueryTab(sess.ID, "tab-1", "SELECT COUNT(*) FROM orders"); err != nil {
		t.Fatal(err)
	}
	timeline, err := a.ExecutionTimeline(0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if timeline.TotalRuns == 0 || len(timeline.Entries) == 0 {
		t.Fatalf("timeline = %+v", timeline)
	}
}
