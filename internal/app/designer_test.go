package app

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

// Studio Phase 4: load -> draft -> preview -> apply (with snapshot
// checkpoint + audit), read-only rejection, saved diagram round-trip.
func TestAppSchemaDesignerDraftFlow(t *testing.T) {
	a := testApp(t)
	session := connectSQLiteWithDDL(t, a, "designer", false,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL UNIQUE)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users (id))`,
	)

	diagram, err := a.LoadDiagram(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(diagram.Tables) != 2 || diagram.ProfileID != session.ProfileID {
		t.Fatalf("loaded diagram = %+v", diagram)
	}
	// Draft: add a tags table + M-N junction, rename orders -> purchases.
	for i := range diagram.Tables {
		if diagram.Tables[i].Name == "orders" {
			diagram.Tables[i].Name = "purchases"
		}
	}
	diagram.Tables = append(diagram.Tables,
		model.DiagramTable{ID: "new:tags", Name: "tags", Type: "table", X: 640,
			Columns: []model.DiagramColumn{
				{ID: "t1", DesignerColumn: model.DesignerColumn{Name: "id", Type: "INTEGER", PrimaryKey: true, AutoIncrement: true}},
				{ID: "t2", DesignerColumn: model.DesignerColumn{Name: "label", Type: "TEXT", Nullable: false, Unique: true}},
			}, Indexes: []model.DiagramIndex{}},
		model.DiagramTable{ID: "new:purchase_tags", Name: "purchase_tags", Type: "table", X: 640, Y: 260,
			Columns: []model.DiagramColumn{
				{ID: "p1", DesignerColumn: model.DesignerColumn{Name: "purchase_id", Type: "INTEGER", PrimaryKey: true, RefTable: "purchases", RefColumn: "id"}},
				{ID: "p2", DesignerColumn: model.DesignerColumn{Name: "tag_id", Type: "INTEGER", PrimaryKey: true, RefTable: "tags", RefColumn: "id"}},
			}, Indexes: []model.DiagramIndex{}},
	)

	preview, err := a.PreviewDiagramDraft(session.ID, diagram)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Valid || len(preview.Statements) != 3 || preview.Destructive {
		t.Fatalf("preview = %+v issues=%v", preview, preview.Issues)
	}

	result, err := a.ApplyDiagramDraft(session.ID, model.DraftApplyRequest{
		Diagram: diagram, SnapshotBefore: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Statements != 3 || result.SnapshotID == 0 {
		t.Fatalf("apply result = %+v", result)
	}
	tables, err := a.ListTables(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, table := range tables {
		names[table.Name] = true
	}
	for _, want := range []string{"users", "purchases", "tags", "purchase_tags"} {
		if !names[want] {
			t.Errorf("table %s missing after apply: %v", want, names)
		}
	}
	if names["orders"] {
		t.Errorf("orders should have been renamed: %v", names)
	}
	// Audit entry written.
	audit, err := a.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range audit {
		if entry.Kind == "designer" {
			found = true
		}
	}
	if !found {
		t.Errorf("designer audit entry missing: %+v", audit)
	}
	// Snapshot checkpoint listed.
	snapshots, err := a.ListSchemaSnapshots(session.ProfileID)
	if err != nil || len(snapshots) == 0 {
		t.Errorf("snapshot checkpoint missing: %v %v", snapshots, err)
	}

	// Saved diagram round-trip (layout + draft in app.db).
	diagram.Name = "Shop schema"
	saved, err := a.SaveDiagram(diagram)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == 0 {
		t.Fatal("saved diagram has no ID")
	}
	list, err := a.ListDiagrams(session.ProfileID)
	if err != nil || len(list) != 1 || list[0].TableCount != 4 {
		t.Fatalf("diagram list = %+v err=%v", list, err)
	}
	loaded, err := a.GetDiagram(saved.ID)
	if err != nil || loaded.Name != "Shop schema" || len(loaded.Tables) != 4 {
		t.Fatalf("loaded diagram = %+v err=%v", loaded, err)
	}
	if err := a.DeleteDiagram(saved.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := a.ListDiagrams(session.ProfileID); len(list) != 0 {
		t.Errorf("diagram not deleted: %+v", list)
	}

	// Diagram -> SQL for another dialect.
	out, err := a.GenerateDiagramSQL(diagram, "postgres")
	if err != nil || !strings.Contains(out.SQL, "CREATE TABLE") {
		t.Fatalf("GenerateDiagramSQL = %+v err=%v", out, err)
	}
}

func TestAppSchemaDesignerReadOnlyCannotApply(t *testing.T) {
	a := testApp(t)
	session := connectSQLiteWithDDL(t, a, "designer-ro", true,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT)`,
	)
	diagram, err := a.LoadDiagram(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	diagram.Tables = append(diagram.Tables, model.DiagramTable{
		ID: "new:x", Name: "extra", Type: "table",
		Columns: []model.DiagramColumn{
			{ID: "x1", DesignerColumn: model.DesignerColumn{Name: "id", Type: "INTEGER", PrimaryKey: true}},
		},
		Indexes: []model.DiagramIndex{},
	})
	preview, err := a.PreviewDiagramDraft(session.ID, diagram)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.ReadOnly || !preview.Valid {
		t.Fatalf("read-only preview = %+v", preview)
	}
	if _, err := a.ApplyDiagramDraft(session.ID, model.DraftApplyRequest{Diagram: diagram}); err == nil ||
		!strings.Contains(err.Error(), "read_only") {
		t.Fatalf("read-only apply err = %v", err)
	}
}
