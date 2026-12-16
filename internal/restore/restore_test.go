package restore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func writeDump(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPreviewDetectsDestructive(t *testing.T) {
	path := writeDump(t, "dump.sql", `
-- Database Engineering Studio backup (postgres)
DROP TABLE IF EXISTS "users" CASCADE;
CREATE TABLE "users" ("id" bigint, "name" text);
INSERT INTO "users" ("id", "name") VALUES (1, 'May'), (2, 'Ko');
DELETE FROM "users";
`)
	preview, err := Preview(path, drivers.Postgres{Schema: "public"},
		model.Profile{Name: "local-pg", Color: "local"})
	if err != nil {
		t.Fatal(err)
	}
	if preview.StatementCount != 4 || preview.DestructiveCount != 2 {
		t.Fatalf("preview = %+v", preview)
	}
	if len(preview.Tables) != 1 || preview.Tables[0] != "users" {
		t.Fatalf("tables = %v", preview.Tables)
	}
	prod, err := Preview(path, drivers.Postgres{}, model.Profile{Name: "prod-pg", Color: "prod"})
	if err != nil || !prod.RequiresExtraConfirm || !prod.TargetProduction {
		t.Fatalf("prod preview = %+v err=%v", prod, err)
	}
}

func TestPreprocessCopyAndDelimiter(t *testing.T) {
	pg := preprocessDump(drivers.Postgres{}, "COPY users (id, name) FROM stdin;\n1\tMay\n2\t\\N\n\\.\nSELECT 1;\n")
	if len(pg) != 2 || !strings.Contains(pg[0].sql, "INSERT INTO") ||
		!strings.Contains(pg[0].sql, "NULL") {
		t.Fatalf("pg copy statements = %+v", pg)
	}
	my := preprocessDump(drivers.MySQL{}, "DELIMITER //\nCREATE PROCEDURE p() BEGIN SELECT 1; SELECT 2; END//\nDELIMITER ;\nSELECT 3;\n")
	if len(my) != 2 || !strings.Contains(my[0].sql, "CREATE PROCEDURE") {
		t.Fatalf("mysql delimiter statements = %+v", my)
	}
}

func TestSQLiteRestoreRoundTripAndGuards(t *testing.T) {
	dir := t.TempDir()
	profile := model.Profile{Name: "local-db", Color: "local", Path: filepath.Join(dir, "target.db")}
	db, err := drivers.SQLite{}.Open(profile, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE old_data (id INTEGER); INSERT INTO old_data VALUES (9)`); err != nil {
		t.Fatal(err)
	}
	dump := writeDump(t, "backup.sql", `
PRAGMA foreign_keys=OFF;
BEGIN TRANSACTION;
DROP TABLE IF EXISTS users;
CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);
INSERT INTO users VALUES (1,'May'),(2,'Ko');
COMMIT;
`)
	// Wrong confirm and read-only both refuse before executing.
	if _, err := Apply(ctx, db, drivers.SQLite{}, profile,
		model.RestoreRequest{FilePath: dump, ConfirmText: "no"}, nil); err == nil {
		t.Fatal("restore without typed confirm ran")
	}
	ro := profile
	ro.ReadOnly = true
	if _, err := Apply(ctx, db, drivers.SQLite{}, ro,
		model.RestoreRequest{FilePath: dump, ConfirmText: "local-db", ExtraConfirm: true}, nil); err == nil ||
		!strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only restore err = %v", err)
	}
	result, err := Apply(ctx, db, drivers.SQLite{}, profile,
		model.RestoreRequest{FilePath: dump, ConfirmText: "local-db"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Executed != result.Total || result.Total == 0 {
		t.Fatalf("result = %+v", result)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("users count=%d err=%v", count, err)
	}
	// Stop-on-error rolls the SQLite restore back.
	bad := writeDump(t, "bad.sql", "CREATE TABLE extra (id INTEGER);\nINSERT INTO missing VALUES (1);\n")
	result, err = Apply(ctx, db, drivers.SQLite{}, profile,
		model.RestoreRequest{FilePath: bad, ConfirmText: "local-db"}, nil)
	if err == nil || result.Executed != 1 {
		t.Fatalf("bad restore result=%+v err=%v", result, err)
	}
	var extra int
	err = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='extra'`).Scan(&extra)
	if err != nil || extra != 0 {
		t.Fatalf("rollback left extra table: %d err=%v", extra, err)
	}
}

func TestSQLiteFileRestore(t *testing.T) {
	dir := t.TempDir()
	srcProfile := model.Profile{Name: "src", Path: filepath.Join(dir, "src.db")}
	src, err := drivers.SQLite{}.Open(srcProfile, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Exec(`CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT);
		INSERT INTO notes VALUES (1,'hello');
		CREATE INDEX idx_notes_body ON notes(body);`); err != nil {
		t.Fatal(err)
	}
	src.Close()

	target := model.Profile{Name: "target", Color: "local", Path: filepath.Join(dir, "target.db")}
	db, err := drivers.SQLite{}.Open(target, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE stale (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	preview, err := Preview(srcProfile.Path, drivers.SQLite{}, target)
	if err != nil || len(preview.Tables) != 1 || preview.Tables[0] != "notes" {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	result, err := Apply(context.Background(), db, drivers.SQLite{}, target,
		model.RestoreRequest{FilePath: srcProfile.Path, ConfirmText: "target"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Executed != 1 {
		t.Fatalf("result=%+v", result)
	}
	var body string
	if err := db.QueryRow(`SELECT body FROM notes WHERE id=1`).Scan(&body); err != nil || body != "hello" {
		t.Fatalf("body=%q err=%v", body, err)
	}
	var stale int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='stale'`).Scan(&stale); err != nil || stale != 0 {
		t.Fatalf("stale table survived: %d err=%v", stale, err)
	}
}
