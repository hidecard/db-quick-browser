package app

import (
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/storage"
)

// Reconnect must never replay a write: a row inserted before the
// drop appears exactly once after reconnecting (twice), and the
// session keeps working. (recovery.ShouldRetry pins the same rule
// for the auto-retry policy; this pins the app-level behaviour.)
func TestReconnectNeverReplaysWrites(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := NewWithStore(store)
	profile, err := store.SaveProfile(model.Profile{
		Name: "rw", Driver: "sqlite", Path: filepath.Join(dir, "data.db"),
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := a.ConnectProfile(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(sess.ID, "CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(sess.ID, "INSERT INTO t VALUES (1, 'a')"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		// Simulate a dropped handle, then reconnect.
		a.mu.Lock()
		a.sessions[sess.ID].db.Close()
		a.mu.Unlock()
		if _, err := a.ReconnectSession(sess.ID); err != nil {
			t.Fatalf("reconnect %d: %v", i, err)
		}
		res, err := a.RunQuery(sess.ID, "SELECT COUNT(*) FROM t")
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Rows[0][0].Value; got != "1" {
			t.Fatalf("after reconnect %d count = %s, want 1 (write replayed?)", i, got)
		}
	}
}
