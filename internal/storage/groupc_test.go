package storage

import (
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"
)

func groupcStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func sampleSnapshot(profileID int64, name string) model.SchemaSnapshot {
	return model.SchemaSnapshot{
		Meta: model.SchemaSnapshotMeta{
			ProfileID: profileID, ProfileName: "shop", Name: name,
			Driver: "sqlite", Database: "shop.db", Hash: "abc123",
		},
		Tables: []model.TableDetail{{
			Table:   model.TableInfo{Name: "orders", Type: "table"},
			Columns: []model.ColumnInfo{{Name: "id", Type: "INTEGER", PK: true}},
		}},
	}
}

func TestSchemaSnapshotRoundTrip(t *testing.T) {
	store := groupcStore(t)
	meta, err := store.SaveSchemaSnapshot(sampleSnapshot(7, "before migration"))
	if err != nil {
		t.Fatal(err)
	}
	if meta.ID == 0 || meta.TableCount != 1 || meta.ColumnCount != 1 || meta.CreatedAt == "" {
		t.Fatalf("meta = %+v", meta)
	}
	list, err := store.ListSchemaSnapshots(7)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if other, _ := store.ListSchemaSnapshots(8); len(other) != 0 {
		t.Fatalf("profile filter leaked: %+v", other)
	}
	full, err := store.GetSchemaSnapshot(meta.ID)
	if err != nil || len(full.Tables) != 1 || full.Tables[0].Columns[0].Name != "id" {
		t.Fatalf("full = %+v err=%v", full, err)
	}
	if full.Tables[0].Indexes == nil || full.Tables[0].ForeignKeys == nil {
		t.Fatal("nil slices not normalised")
	}
	if err := store.RenameSchemaSnapshot(meta.ID, "renamed"); err != nil {
		t.Fatal(err)
	}
	if list, _ := store.ListSchemaSnapshots(0); list[0].Name != "renamed" {
		t.Fatalf("rename failed: %+v", list)
	}
	if err := store.DeleteSchemaSnapshot(meta.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetSchemaSnapshot(meta.ID); err == nil {
		t.Fatal("deleted snapshot still readable")
	}
}

func TestQueryPresetRoundTrip(t *testing.T) {
	store := groupcStore(t)
	saved, err := store.SaveQueryPreset(model.QueryPreset{
		Name: "Daily sales", SQL: "SELECT * FROM orders WHERE city = :city",
		Tags: []string{"Sales", "daily", "sales"}, Bookmarked: true,
		Parameters: []model.QueryParameter{{Name: "city", Type: "text", DefaultValue: "Yangon"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Tags) != 2 || len(saved.Parameters) != 1 ||
		saved.Parameters[0].DefaultValue != "Yangon" {
		t.Fatalf("saved = %+v", saved)
	}
	plain, err := store.SaveQueryPreset(model.QueryPreset{
		Name: "Plain", SQL: "SELECT 1", Template: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := store.ListQueryPresets()
	if err != nil || len(list) != 2 || list[0].ID != saved.ID {
		t.Fatalf("bookmarked must sort first: %+v err=%v", list, err)
	}
	saved.Name = "Daily sales v2"
	if _, err := store.SaveQueryPreset(saved); err != nil {
		t.Fatal(err)
	}
	if list, _ := store.ListQueryPresets(); list[0].Name != "Daily sales v2" {
		t.Fatalf("update failed: %+v", list[0])
	}
	if err := store.DeleteQueryPreset(plain.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveQueryPreset(model.QueryPreset{SQL: "SELECT 1"}); err == nil {
		t.Fatal("nameless preset accepted")
	}
}
