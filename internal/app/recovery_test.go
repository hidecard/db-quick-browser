package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/storage"
)

// Reconnect re-establishes the session in place (same ID), re-applies
// read-only, and never replays statements. SQLite stands in for the
// transport; the SSH-tunnel/read-only path is the shared
// establishSession used by both connect and reconnect.
func TestReconnectSessionSameIDReadOnlyReapplied(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := NewWithStore(store)
	dbPath := filepath.Join(dir, "data.db")
	// Create the user database with a table via a writable profile.
	rw, err := store.SaveProfile(model.Profile{Name: "rw", Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := a.ConnectProfile(rw.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(sess.ID, "CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(sess.ID, "INSERT INTO t VALUES (1, 'a')"); err != nil {
		t.Fatal(err)
	}
	a.Disconnect(sess.ID)

	ro, err := store.SaveProfile(model.Profile{Name: "ro", Driver: "sqlite", Path: dbPath, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	sess, err = a.ConnectProfile(ro.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.PingSession(sess.ID); err != nil {
		t.Fatalf("ping live session: %v", err)
	}
	// Simulate a dropped handle, then reconnect.
	a.mu.Lock()
	a.sessions[sess.ID].db.Close()
	a.mu.Unlock()
	fresh, err := a.ReconnectSession(sess.ID)
	if err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	if fresh.ID != sess.ID {
		t.Fatalf("session ID changed: %q -> %q", sess.ID, fresh.ID)
	}
	if !fresh.ReadOnly {
		t.Fatal("read-only lost on reconnect")
	}
	if err := a.PingSession(sess.ID); err != nil {
		t.Fatalf("ping after reconnect: %v", err)
	}
	page, err := a.FetchPage(sess.ID, model.PageRequest{Table: "t", Page: 1, PageSize: 10})
	if err != nil || len(page.Rows) != 1 {
		t.Fatalf("fetch after reconnect: rows=%v err=%v", page.Rows, err)
	}
	// Read-only layer re-applied: writes still refused after reconnect.
	if _, err := a.RunQuery(sess.ID, "INSERT INTO t VALUES (2, 'b')"); err == nil {
		t.Fatal("write succeeded on read-only session after reconnect")
	}
}

func TestPingUnknownSessionIsConnectionLost(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := NewWithStore(store)
	err = a.PingSession("session-999")
	if err == nil || !strings.Contains(err.Error(), "reconnect") {
		t.Fatalf("ping unknown session err = %v", err)
	}
	if _, err := a.ReconnectSession("session-999"); err == nil {
		t.Fatal("reconnect unknown session must fail")
	}
}

func TestMapErrorConnectionLost(t *testing.T) {
	for _, raw := range []string{
		"read tcp: connection reset by peer",
		"Error 2006: MySQL server has gone away",
		"pq: server closed the connection unexpectedly",
	} {
		err := mapError(errors.New(raw))
		ae, ok := err.(*model.AppError)
		if !ok || ae.Code != "connection_lost" || !ae.Retryable {
			t.Errorf("mapError(%q) = %v, want connection_lost retryable", raw, err)
		}
	}
	// Auth errors must not be masked as connection loss.
	err := mapError(errors.New("password authentication failed for user \"x\""))
	if ae, ok := err.(*model.AppError); !ok || ae.Code != "auth_failed" {
		t.Errorf("auth mapError = %v", err)
	}
}

func TestRecoveryNoteEmptyOnCleanOpen(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if note := NewWithStore(store).RecoveryNote(); note != "" {
		t.Fatalf("RecoveryNote = %q, want empty", note)
	}
}
