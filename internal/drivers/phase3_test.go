package drivers

import (
	"context"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestAnalyzeStatement(t *testing.T) {
	cases := []struct {
		sql          string
		kind         string
		hasWhere     bool
		target       string
		needsConfirm string
	}{
		{"SELECT * FROM users WHERE id = 1", "select", true, "", ""},
		{"UPDATE users SET name = 'x'", "update", false, "users", "where"},
		{"UPDATE users SET name = 'x' WHERE id = 1", "update", true, "users", ""},
		// WHERE inside a string literal does not count.
		{"UPDATE users SET note = 'where are you'", "update", false, "users", "where"},
		// WHERE only in a subquery does not count.
		{"DELETE FROM users WHERE id IN (SELECT user_id FROM orders WHERE total > 0)",
			"delete", true, "users", ""},
		{"UPDATE users SET total = (SELECT MAX(total) FROM orders WHERE paid = 1)",
			"update", false, "users", "where"},
		// WHERE in a comment does not count.
		{"DELETE FROM users -- where id = 1\n", "delete", false, "users", "where"},
		{"/* where */ DELETE FROM users", "delete", false, "users", "where"},
		{"DELETE FROM users WHERE id = 1", "delete", true, "users", ""},
		// Quoted + schema-qualified targets.
		{`UPDATE "public"."Users" SET name = 'x'`, "update", false, "Users", "where"},
		{"DELETE FROM `shop`.`orders`", "delete", false, "orders", "where"},
		{"UPDATE OR IGNORE users SET name = 'x'", "update", false, "users", "where"},
		// Destructive DDL: type the table name.
		{"DROP TABLE users", "ddl", false, "users", "type-name"},
		{"DROP TABLE IF EXISTS public.users CASCADE", "ddl", false, "users", "type-name"},
		{`DROP TABLE "order items"`, "ddl", false, "order items", "type-name"},
		{"TRUNCATE users", "ddl", false, "users", "type-name"},
		{"TRUNCATE TABLE ONLY users RESTART IDENTITY", "ddl", false, "users", "type-name"},
		{"ALTER TABLE users ADD COLUMN age INT", "ddl", false, "users", "type-name"},
		{"ALTER TABLE IF EXISTS users DROP COLUMN age", "ddl", false, "users", "type-name"},
		// Non-table DROP still confirms, with no target to type.
		{"DROP INDEX idx_users_name", "ddl", false, "", "type-name"},
		// Dollar-quoted string containing WHERE.
		{"UPDATE t SET body = $$where x$$", "update", false, "t", "where"},
		// CTE-wrapped delete: WHERE at depth 0 after the CTE counts.
		{"WITH a AS (SELECT id FROM t WHERE x = 1) DELETE FROM users WHERE id IN (SELECT id FROM a)",
			"delete", true, "", ""},
		{"INSERT INTO users(name) VALUES ('x')", "insert", false, "users", ""}, // target for audit log (Studio Phase 3)
	}
	for _, tc := range cases {
		got := AnalyzeStatement(tc.sql)
		if got.Kind != tc.kind || got.HasWhere != tc.hasWhere ||
			got.TargetTable != tc.target || got.NeedsConfirm != tc.needsConfirm {
			t.Errorf("AnalyzeStatement(%q) = %+v, want kind=%s hasWhere=%v target=%q confirm=%q",
				tc.sql, got, tc.kind, tc.hasWhere, tc.target, tc.needsConfirm)
		}
		if tc.needsConfirm != "" && got.Message == "" {
			t.Errorf("AnalyzeStatement(%q) needs confirm but message empty", tc.sql)
		}
		if tc.needsConfirm == "" && got.Message != "" {
			t.Errorf("AnalyzeStatement(%q) message = %q, want empty", tc.sql, got.Message)
		}
	}
}

func TestSQLiteIncomingForeignKeys(t *testing.T) {
	db, _ := fixtureDB(t, false)
	defer db.Close()
	// Implicit PK reference (no column named) + explicit reference.
	if _, err := db.Exec(`CREATE TABLE notes (
		id INTEGER PRIMARY KEY,
		author_id INTEGER REFERENCES users,
		editor_id INTEGER REFERENCES users(id) ON DELETE SET NULL)`); err != nil {
		t.Fatal(err)
	}
	d := SQLite{}
	incoming, err := d.ListIncomingForeignKeys(context.Background(), db, "users")
	if err != nil {
		t.Fatal(err)
	}
	byFrom := map[string]string{}
	for _, fk := range incoming {
		byFrom[fk.FromTable+"."+fk.FromColumn] = fk.ToColumn + "/" + fk.OnDelete
	}
	want := map[string]string{
		"orders.user_id":  "id/NO ACTION",
		"notes.author_id": "id/NO ACTION", // implicit PK resolved
		"notes.editor_id": "id/SET NULL",
	}
	if len(incoming) != len(want) {
		t.Fatalf("incoming = %+v", incoming)
	}
	for k, v := range want {
		if byFrom[k] != v {
			t.Errorf("incoming[%s] = %q, want %q (all: %+v)", k, byFrom[k], v, incoming)
		}
	}
	none, err := d.ListIncomingForeignKeys(context.Background(), db, "orders")
	if err != nil || len(none) != 0 {
		t.Fatalf("incoming for orders = %+v err=%v", none, err)
	}
}

func TestMySQLConfigClientFoundRows(t *testing.T) {
	cfg, err := BuildMySQLConfig(model.Profile{Host: "127.0.0.1", Database: "shop", Username: "app"}, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ClientFoundRows {
		t.Fatal("ClientFoundRows must be on for affected-rows verification")
	}
}
