package designer

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func liveDetails() []model.TableDetail {
	return []model.TableDetail{
		{
			Table: model.TableInfo{Name: "users", Type: "table"},
			Columns: []model.ColumnInfo{
				{Name: "id", Type: "INTEGER", PK: true, PKPosition: 1},
				{Name: "email", Type: "TEXT", NotNull: true},
				{Name: "bio", Type: "TEXT"},
			},
			Indexes: []model.IndexInfo{
				{Name: "sqlite_autoindex_users_1", Unique: true, Columns: []string{"email"}},
				{Name: "idx_users_bio", Columns: []string{"bio"}},
			},
		},
		{
			Table: model.TableInfo{Name: "orders", Type: "table"},
			Columns: []model.ColumnInfo{
				{Name: "id", Type: "INTEGER", PK: true, PKPosition: 1},
				{Name: "user_id", Type: "INTEGER", NotNull: true},
				{Name: "total", Type: "NUMERIC(10,2)"},
			},
			ForeignKeys: []model.FKInfo{
				{FromColumn: "user_id", ToTable: "users", ToColumn: "id", OnDelete: "CASCADE", OnUpdate: "NO ACTION"},
			},
		},
	}
}

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "designer.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL UNIQUE, bio TEXT)`,
		`CREATE INDEX idx_users_bio ON users (bio)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE, total NUMERIC(10,2))`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func tableByName(d model.Diagram, name string) *model.DiagramTable {
	for i := range d.Tables {
		if d.Tables[i].Name == name {
			return &d.Tables[i]
		}
	}
	return nil
}

func TestFromDetailsReverseEngineers(t *testing.T) {
	diagram := FromDetails(liveDetails(), "sqlite")
	users := tableByName(diagram, "users")
	orders := tableByName(diagram, "orders")
	if users == nil || orders == nil {
		t.Fatalf("tables missing: %+v", diagram.Tables)
	}
	if users.X >= orders.X {
		t.Errorf("referenced table should be left of dependent: users.x=%v orders.x=%v", users.X, orders.X)
	}
	var email *model.DiagramColumn
	for i := range users.Columns {
		if users.Columns[i].Name == "email" {
			email = &users.Columns[i]
		}
	}
	if email == nil || !email.Unique || email.Nullable {
		t.Errorf("email should be unique NOT NULL: %+v", email)
	}
	if len(users.Indexes) != 1 || users.Indexes[0].Name != "idx_users_bio" {
		t.Errorf("managed indexes = %+v, want only idx_users_bio", users.Indexes)
	}
	var userID *model.DiagramColumn
	for i := range orders.Columns {
		if orders.Columns[i].Name == "user_id" {
			userID = &orders.Columns[i]
		}
	}
	if userID == nil || userID.RefTable != "users" || userID.RefColumn != "id" || userID.OnDelete != "CASCADE" {
		t.Errorf("FK not reverse-engineered: %+v", userID)
	}
	// Unchanged draft previews clean with no statements.
	preview := Preview(drivers.SQLite{}, diagram, liveDetails(), false)
	if !preview.Valid || len(preview.Statements) != 0 || len(preview.Changes) != 0 {
		t.Errorf("unchanged draft preview = %+v issues=%v", preview, preview.Issues)
	}
}

func TestDraftApplySQLite(t *testing.T) {
	db := openDB(t)
	diagram := FromDetails(liveDetails(), "sqlite")
	users := tableByName(diagram, "users")
	// Drop bio column (and its index goes with it in the draft).
	users.Columns = users.Columns[:2]
	users.Indexes = nil
	// 1-1 relationship: profile table with unique FK to users.
	diagram.Tables = append(diagram.Tables, model.DiagramTable{
		ID: "new:profiles", Name: "profiles", Type: "table", X: 600, Y: 24,
		Columns: []model.DiagramColumn{
			{ID: "c1", DesignerColumn: model.DesignerColumn{Name: "id", Type: "INTEGER", PrimaryKey: true, AutoIncrement: true}},
			{ID: "c2", DesignerColumn: model.DesignerColumn{Name: "user_id", Type: "INTEGER", Nullable: false, Unique: true, RefTable: "users", RefColumn: "id", OnDelete: "CASCADE"}},
		},
		Indexes: []model.DiagramIndex{},
	})
	// M-N junction between users and orders.
	diagram.Tables = append(diagram.Tables, model.DiagramTable{
		ID: "new:user_orders", Name: "user_orders", Type: "table", X: 600, Y: 300,
		Columns: []model.DiagramColumn{
			{ID: "c3", DesignerColumn: model.DesignerColumn{Name: "user_id", Type: "INTEGER", PrimaryKey: true, RefTable: "users", RefColumn: "id"}},
			{ID: "c4", DesignerColumn: model.DesignerColumn{Name: "order_id", Type: "INTEGER", PrimaryKey: true, RefTable: "orders", RefColumn: "id"}},
		},
		Indexes: []model.DiagramIndex{},
	})

	preview := Preview(drivers.SQLite{}, diagram, liveDetails(), false)
	if !preview.Valid {
		t.Fatalf("preview invalid: %v", preview.Issues)
	}
	if !preview.Destructive || preview.ConfirmText != ConfirmDropText {
		t.Errorf("drop column should be destructive with confirm: %+v", preview)
	}
	joined := strings.Join(preview.Statements, "\n")
	for _, want := range []string{"CREATE TABLE \"profiles\"", "UNIQUE", "CREATE TABLE \"user_orders\"", "PRIMARY KEY (\"user_id\", \"order_id\")", "DROP COLUMN \"bio\""} {
		if !strings.Contains(joined, want) {
			t.Errorf("preview missing %q:\n%s", want, joined)
		}
	}
	// Confirm gate.
	if _, _, err := Apply(context.Background(), db, drivers.SQLite{}, diagram, liveDetails(), false, ""); err == nil ||
		!strings.Contains(err.Error(), "confirm_required") {
		t.Fatalf("apply without confirm err = %v", err)
	}
	// Read-only gate.
	if _, _, err := Apply(context.Background(), db, drivers.SQLite{}, diagram, liveDetails(), true, ConfirmDropText); err == nil ||
		!strings.Contains(err.Error(), "read_only") {
		t.Fatalf("read-only apply err = %v", err)
	}
	_, result, err := Apply(context.Background(), db, drivers.SQLite{}, diagram, liveDetails(), false, ConfirmDropText)
	if err != nil {
		t.Fatal(err)
	}
	if result.Statements != len(preview.Statements) {
		t.Errorf("applied %d statements, preview had %d", result.Statements, len(preview.Statements))
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('profiles','user_orders')`).Scan(&count); err != nil || count != 2 {
		t.Errorf("junction/profile tables = %d, err=%v", count, err)
	}
	var bio int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='bio'`).Scan(&bio); err != nil || bio != 0 {
		t.Errorf("bio column still present: %d err=%v", bio, err)
	}
}

func TestValidationIssues(t *testing.T) {
	diagram := FromDetails(liveDetails(), "sqlite")
	orders := tableByName(diagram, "orders")
	// Orphan FK + type mismatch + unsupported type change.
	orders.Columns = append(orders.Columns, model.DiagramColumn{
		ID: "cx", DesignerColumn: model.DesignerColumn{Name: "ghost_id", Type: "INTEGER", Nullable: true, RefTable: "ghosts", RefColumn: "id"},
	})
	orders.Columns[2].Type = "TEXT" // total NUMERIC -> TEXT on existing column
	preview := Preview(drivers.SQLite{}, diagram, liveDetails(), false)
	if preview.Valid || len(preview.Statements) != 0 {
		t.Fatalf("invalid draft should have no statements: %+v", preview)
	}
	joined := ""
	for _, i := range preview.Issues {
		joined += i.Message + "\n"
	}
	for _, want := range []string{"orphan foreign key", "type change"} {
		if !strings.Contains(joined, want) {
			t.Errorf("issues missing %q:\n%s", want, joined)
		}
	}
	// Apply refuses invalid drafts.
	db := openDB(t)
	if _, _, err := Apply(context.Background(), db, drivers.SQLite{}, diagram, liveDetails(), false, ConfirmDropText); err == nil ||
		!strings.Contains(err.Error(), "invalid_draft") {
		t.Fatalf("invalid apply err = %v", err)
	}
}

func TestRenameAndDropOrder(t *testing.T) {
	diagram := FromDetails(liveDetails(), "sqlite")
	users := tableByName(diagram, "users")
	users.Name = "customers"
	orders := tableByName(diagram, "orders")
	for i := range orders.Columns {
		if orders.Columns[i].RefTable == "users" {
			orders.Columns[i].RefTable = "customers"
		}
	}
	preview := Preview(drivers.SQLite{}, diagram, liveDetails(), false)
	if !preview.Valid || len(preview.Statements) != 1 ||
		!strings.Contains(preview.Statements[0], `RENAME TO "customers"`) {
		t.Fatalf("rename preview = %+v issues=%v", preview, preview.Issues)
	}

	// Dropping both: child (orders) before parent (users).
	diagram = FromDetails(liveDetails(), "sqlite")
	for i := range diagram.Tables {
		diagram.Tables[i].Deleted = true
	}
	preview = Preview(drivers.SQLite{}, diagram, liveDetails(), false)
	if !preview.Valid || len(preview.Statements) != 2 {
		t.Fatalf("drop preview = %+v issues=%v", preview, preview.Issues)
	}
	if !strings.Contains(preview.Statements[0], `"orders"`) || !strings.Contains(preview.Statements[1], `"users"`) {
		t.Errorf("drop order wrong: %v", preview.Statements)
	}
}

func TestGenerateSQLDialectsAndCycle(t *testing.T) {
	diagram := FromDetails(liveDetails(), "sqlite")
	for _, dialect := range []string{"sqlite", "postgres", "mysql", "sqlserver", "oracle"} {
		out, err := GenerateSQL(dialect, diagram)
		if err != nil {
			t.Fatalf("%s: %v", dialect, err)
		}
		if !strings.Contains(out.SQL, "CREATE TABLE") || !strings.Contains(out.SQL, "users") {
			t.Errorf("%s SQL missing create:\n%s", dialect, out.SQL)
		}
		if hasErrors(out.Issues) {
			t.Errorf("%s issues: %v", dialect, out.Issues)
		}
	}
	// FK cycle on PostgreSQL: create without refs, then add FKs.
	cycle := model.Diagram{Tables: []model.DiagramTable{
		{ID: "a", Name: "a", Type: "table", Columns: []model.DiagramColumn{
			{ID: "a1", DesignerColumn: model.DesignerColumn{Name: "id", Type: "INTEGER", PrimaryKey: true}},
			{ID: "a2", DesignerColumn: model.DesignerColumn{Name: "b_id", Type: "INTEGER", Nullable: true, RefTable: "b", RefColumn: "id"}},
		}},
		{ID: "b", Name: "b", Type: "table", Columns: []model.DiagramColumn{
			{ID: "b1", DesignerColumn: model.DesignerColumn{Name: "id", Type: "INTEGER", PrimaryKey: true}},
			{ID: "b2", DesignerColumn: model.DesignerColumn{Name: "a_id", Type: "INTEGER", Nullable: true, RefTable: "a", RefColumn: "id"}},
		}},
	}}
	preview := Preview(drivers.Postgres{Schema: "public"}, cycle, nil, false)
	if !preview.Valid {
		t.Fatalf("cycle preview invalid: %v", preview.Issues)
	}
	joined := strings.Join(preview.Statements, "\n")
	if strings.Count(joined, "ADD CONSTRAINT") != 2 {
		t.Errorf("cycle should defer 2 FK constraints:\n%s", joined)
	}
}
