package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestOpenCreatesRotatingBackupAndRestoresCorrupt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveProfile(model.Profile{Name: "keepme", Driver: "sqlite", Path: "/tmp/x.db"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen so the post-open backup includes the profile, then close.
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if got := BackupFiles(path); len(got) == 0 {
		t.Fatal("expected rotating backup after open")
	}
	// Corrupt the main file beyond recognition.
	if err := os.WriteFile(path, []byte(strings.Repeat("not a database!", 512)), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatalf("corrupt app.db must recover, got %v", err)
	}
	defer store.Close()
	if store.RecoveryNote == "" || !strings.Contains(store.RecoveryNote, "restored from backup") {
		t.Fatalf("RecoveryNote = %q", store.RecoveryNote)
	}
	profiles, err := store.ListProfiles()
	if err != nil || len(profiles) != 1 || profiles[0].Name != "keepme" {
		t.Fatalf("profiles after restore = %+v err=%v", profiles, err)
	}
	// Corrupt file preserved, never deleted.
	entries, _ := os.ReadDir(dir)
	found := false
	for _, e := range entries {
		if strings.Contains(e.Name(), ".corrupt-") && !strings.HasSuffix(e.Name(), "-wal") {
			found = true
		}
	}
	if !found {
		t.Fatal("corrupt file was not preserved")
	}
}

func TestCorruptWithoutBackupStartsFreshAndPreserves(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.db")
	if err := os.WriteFile(path, []byte(strings.Repeat("garbage", 1024)), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if !strings.Contains(store.RecoveryNote, "fresh one was started") {
		t.Fatalf("RecoveryNote = %q", store.RecoveryNote)
	}
	if profiles, err := store.ListProfiles(); err != nil || len(profiles) != 0 {
		t.Fatalf("fresh store profiles = %+v err=%v", profiles, err)
	}
}

func TestUIStateRoundTripExtended(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	want := model.UIState{ProfileID: 7, Table: "users", Tab: "explore", ExploreSection: "notebook", SideCollapsed: true}
	if err := store.SetUIState(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetUIState()
	if err != nil || got != want {
		t.Fatalf("UIState = %+v err=%v, want %+v", got, err, want)
	}
}

func TestBackupRotationKeepsLastN(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.db")
	for i := 0; i < BackupKeep+3; i++ {
		store, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		store.Close()
	}
	if got := BackupFiles(path); len(got) != BackupKeep {
		t.Fatalf("backups = %v, want %d", got, BackupKeep)
	}
}
