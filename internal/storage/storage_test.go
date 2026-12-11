package storage

import (
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestProfileCRUDAndHistory(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	saved, err := store.SaveProfile(model.Profile{
		Name: "atuthin-local", Driver: "sqlite", Path: "/tmp/atuthin.db",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == 0 || saved.Color != "local" || saved.ConnectTimeoutSec != 5 || saved.QueryTimeoutSec != 30 {
		t.Fatalf("defaults not applied: %+v", saved)
	}

	prod, err := store.SaveProfile(model.Profile{
		Name: "easyzay-prod", Driver: "sqlite", Path: "/tmp/prod.db", ReadOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if prod.Color != "prod" || !prod.ReadOnly {
		t.Fatalf("prod profile = %+v", prod)
	}

	// Update.
	saved.Name = "atuthin-renamed"
	updated, err := store.SaveProfile(saved)
	if err != nil || updated.Name != "atuthin-renamed" || updated.CreatedAt != saved.CreatedAt {
		t.Fatalf("update = %+v err=%v", updated, err)
	}

	profiles, err := store.ListProfiles()
	if err != nil || len(profiles) != 2 {
		t.Fatalf("list = %d err=%v", len(profiles), err)
	}

	if err := store.DeleteProfile(prod.ID); err != nil {
		t.Fatal(err)
	}
	profiles, _ = store.ListProfiles()
	if len(profiles) != 1 {
		t.Fatalf("after delete = %d", len(profiles))
	}
	if _, err := store.GetProfile(9999); err == nil {
		t.Fatal("missing profile did not error")
	}
	if _, err := store.SaveProfile(model.Profile{}); err == nil {
		t.Fatal("nameless profile accepted")
	}

	// History round-trip, newest first.
	if err := store.AddHistory(model.HistoryEntry{
		ProfileID: saved.ID, SQL: "SELECT 1", Kind: "select",
		DurationMs: 3, RowsReturned: 1, Success: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddHistory(model.HistoryEntry{
		ProfileID: saved.ID, SQL: "DROP TABLE x", Kind: "ddl",
		Success: false, Error: "read_only",
	}); err != nil {
		t.Fatal(err)
	}
	history, err := store.ListHistory(10)
	if err != nil || len(history) != 2 {
		t.Fatalf("history = %d err=%v", len(history), err)
	}
	if history[0].SQL != "DROP TABLE x" || history[0].Success {
		t.Fatalf("newest first wrong: %+v", history[0])
	}

	// Saved queries + settings tables work.
	if _, err := store.SaveQuery(model.SavedQuery{Name: "daily", SQL: "SELECT 1"}); err != nil {
		t.Fatal(err)
	}
	queries, err := store.ListSavedQueries()
	if err != nil || len(queries) != 1 {
		t.Fatalf("saved queries = %d err=%v", len(queries), err)
	}
	if err := store.SetSetting("pageSize", "500"); err != nil {
		t.Fatal(err)
	}
	if got := store.GetSetting("pageSize", "100"); got != "500" {
		t.Fatalf("setting = %q", got)
	}
	if got := store.GetSetting("missing", "fallback"); got != "fallback" {
		t.Fatalf("fallback = %q", got)
	}
}
