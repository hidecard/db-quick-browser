package backup_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/backup"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
)

func sqliteFixture(t *testing.T, readOnly bool) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source.db")
	d := drivers.SQLite{}
	db, err := d.Open(model.Profile{Path: path}, "")
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE orgs (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT,
			org_id INTEGER REFERENCES orgs(id), avatar BLOB)`,
		`CREATE VIEW user_names AS SELECT id, name FROM users`,
		`INSERT INTO orgs VALUES (1, 'Acme'), (2, 'Globex')`,
		`INSERT INTO users VALUES (1, 'Arkar', 1, x'dead'), (2, 'Thiri', 2, NULL),
			(3, 'May', NULL, NULL)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if !readOnly {
		t.Cleanup(func() { db.Close() })
		return db, path
	}
	db.Close()
	ro, err := d.Open(model.Profile{Path: path, ReadOnly: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ro.Close() })
	return ro, path
}

func TestBackupSQLiteRoundTrip(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		db, path := sqliteFixture(t, readOnly)
		svc := schema.New(drivers.SQLite{}, db)
		dest := filepath.Join(t.TempDir(), "backup.db")
		var progressRows int64
		result, err := backup.Dump(context.Background(), db, drivers.SQLite{}, svc,
			path, dest, func(rows, bytes int64) { progressRows = rows })
		if err != nil {
			t.Fatalf("readOnly=%v dump: %v", readOnly, err)
		}
		if result.Tables != 2 || result.Rows != 5 || result.Bytes == 0 ||
			result.FilePath != dest || progressRows != 5 {
			t.Fatalf("readOnly=%v result = %+v progressRows=%d", readOnly, result, progressRows)
		}
		// Open the copy fresh and compare contents.
		copyDB, err := drivers.SQLite{}.Open(
			model.Profile{Path: dest, ReadOnly: true}, "")
		if err != nil {
			t.Fatal(err)
		}
		var users, orgs int
		var name string
		var avatar []byte
		if err := copyDB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
			t.Fatal(err)
		}
		if err := copyDB.QueryRow(`SELECT COUNT(*) FROM orgs`).Scan(&orgs); err != nil {
			t.Fatal(err)
		}
		if err := copyDB.QueryRow(
			`SELECT name, avatar FROM users WHERE id = 1`).Scan(&name, &avatar); err != nil {
			t.Fatal(err)
		}
		copyDB.Close()
		if users != 3 || orgs != 2 || name != "Arkar" ||
			len(avatar) != 2 || avatar[0] != 0xde {
			t.Fatalf("readOnly=%v copy: users=%d orgs=%d name=%q avatar=%v",
				readOnly, users, orgs, name, avatar)
		}
	}
}

func TestBackupSQLiteCancelledRemovesPartial(t *testing.T) {
	db, path := sqliteFixture(t, false)
	svc := schema.New(drivers.SQLite{}, db)
	dest := filepath.Join(t.TempDir(), "backup.db")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := backup.Dump(ctx, db, drivers.SQLite{}, svc, path, dest, nil); err == nil {
		t.Fatal("cancelled dump succeeded")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("partial backup left behind: %v", err)
	}
}
