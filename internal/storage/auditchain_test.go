package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

// TestAuditHashChainAppend: AddAudit stamps actor + chained hashes;
// ListAudit/ListAllAuditAscending return them.
func TestAuditHashChainAppend(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	for _, kind := range []string{"update", "insert", "delete"} {
		if err := store.AddAudit(model.AuditEntry{
			ProfileID: 1, ProfileName: "shop", Table: "users", Kind: kind,
			Affected: 1, SQLPreview: "UPDATE users SET name = ?",
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, truncated, err := store.ListAllAuditAscending()
	if err != nil || truncated || len(entries) != 3 {
		t.Fatalf("ascending = %d truncated=%v err=%v", len(entries), truncated, err)
	}
	prev := ""
	for i, e := range entries {
		if e.Actor == "" {
			t.Errorf("entry %d has no actor", e.ID)
		}
		if e.PrevHash != prev {
			t.Errorf("entry %d prevHash = %q, want %q", e.ID, e.PrevHash, prev)
		}
		if e.EntryHash == "" || model.AuditEntryHash(e) != e.EntryHash {
			t.Errorf("entry %d hash does not recompute: %+v", e.ID, e)
		}
		if i > 0 && e.ID <= entries[i-1].ID {
			t.Errorf("not ascending: %+v", entries)
		}
		prev = e.EntryHash
	}
	// Newest-first list carries the same chain fields.
	latest, err := store.ListAudit(1)
	if err != nil || len(latest) != 1 || latest[0].EntryHash != prev || latest[0].Actor == "" {
		t.Fatalf("ListAudit = %+v err=%v", latest, err)
	}
	// Explicit actor/createdAt are respected (tests, imports).
	if err := store.AddAudit(model.AuditEntry{
		ProfileName: "shop", Table: "users", Kind: "update", Affected: 1,
		Actor: "aye", CreatedAt: "2026-12-17T08:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	entries, _, _ = store.ListAllAuditAscending()
	last := entries[len(entries)-1]
	if last.Actor != "aye" || last.CreatedAt != "2026-12-17T08:00:00Z" ||
		last.PrevHash != prev || model.AuditEntryHash(last) != last.EntryHash {
		t.Fatalf("explicit actor entry = %+v", last)
	}
}

// TestAuditChainMigrationFromPreV17: an app.db whose audit_log has no
// chain columns migrates in place; old rows stay pre-chain (empty
// hashes, never backfilled) and the chain starts at the next entry.
func TestAuditChainMigrationFromPreV17(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO meta(key, value) VALUES('schema_version', '16')`,
		`CREATE TABLE audit_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL DEFAULT 0,
			profile_name TEXT NOT NULL DEFAULT '',
			table_name TEXT NOT NULL,
			kind TEXT NOT NULL,
			affected INTEGER NOT NULL DEFAULT 0,
			sql_preview TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`INSERT INTO audit_log(profile_name, table_name, kind, affected, sql_preview, created_at)
		 VALUES('shop', 'users', 'update', 1, 'UPDATE ...', '2026-12-01T09:00:00Z')`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture %q: %v", stmt, err)
		}
	}
	db.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.AddAudit(model.AuditEntry{
		ProfileName: "shop", Table: "users", Kind: "insert", Affected: 1,
		SQLPreview: "INSERT ...",
	}); err != nil {
		t.Fatal(err)
	}
	entries, truncated, err := store.ListAllAuditAscending()
	if err != nil || truncated || len(entries) != 2 {
		t.Fatalf("entries = %+v truncated=%v err=%v", entries, truncated, err)
	}
	if entries[0].EntryHash != "" || entries[0].Actor != "" {
		t.Fatalf("pre-v17 row was backfilled: %+v", entries[0])
	}
	if entries[1].PrevHash != "" || entries[1].EntryHash == "" ||
		model.AuditEntryHash(entries[1]) != entries[1].EntryHash {
		t.Fatalf("first chained entry = %+v", entries[1])
	}
	var version string
	if err := store.db.QueryRow(
		`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "17" {
		t.Fatalf("schema_version = %q, want 17", version)
	}
}
