package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/storage"
)

func testApp(t *testing.T) *App {
	t.Helper()
	store, err := storage.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return NewWithStore(store)
}

func TestParseConnectionURLDraftFlow(t *testing.T) {
	a := testApp(t)
	draft, err := a.ParseConnectionURL(
		"postgres://app:s3cret@prod-db.example.com:5432/shop?sslmode=require")
	if err != nil {
		t.Fatal(err)
	}
	if !draft.PasswordSet || draft.DraftToken == "" {
		t.Fatalf("draft = %+v", draft)
	}
	if draft.Profile.Password != "" || !draft.Profile.ReadOnly || draft.Profile.Color != "prod" {
		t.Fatalf("draft profile = %+v", draft.Profile)
	}
	// Token peeks for TestConnection without consuming...
	if pw := a.passwordFor(draft.Profile); pw != "s3cret" {
		t.Fatalf("passwordFor peek = %q", pw)
	}
	if pw := a.passwordFor(draft.Profile); pw != "s3cret" {
		t.Fatalf("passwordFor second peek = %q", pw)
	}
	// ...and is consumed on save.
	saved, err := a.SaveProfile(draft.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Password != "" || saved.DraftToken != "" || !saved.HasPassword || saved.SecretRef == "" {
		t.Fatalf("saved = %+v", saved)
	}
	if _, ok := a.resolveDraftPassword(draft.DraftToken, false); ok {
		t.Fatal("draft token not consumed on save")
	}
	// Stored secret resolves for connect.
	if pw := a.storedSecret(saved); pw != "s3cret" {
		t.Fatalf("storedSecret = %q", pw)
	}
	// List never returns the password.
	profiles, err := a.ListProfiles()
	if err != nil || len(profiles) != 1 {
		t.Fatalf("profiles = %+v err=%v", profiles, err)
	}
	if profiles[0].Password != "" || !profiles[0].HasPassword {
		t.Fatalf("listed profile = %+v", profiles[0])
	}
	// Delete removes profile + secret.
	if err := a.DeleteProfile(saved.ID); err != nil {
		t.Fatal(err)
	}
	if pw := a.storedSecret(saved); pw != "" {
		t.Fatalf("secret survived delete: %q", pw)
	}
}

func TestSaveProfileExplicitPasswordAndUIState(t *testing.T) {
	a := testApp(t)
	saved, err := a.SaveProfile(model.Profile{
		Name: "shop-mysql", Driver: "mysql", Host: "127.0.0.1", Port: 3306,
		Database: "shop", Username: "app", Password: "pw123",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.TLSMode != "preferred" || !saved.HasPassword {
		t.Fatalf("saved = %+v", saved)
	}
	defer a.DeleteProfile(saved.ID)
	if pw := a.passwordFor(model.Profile{ID: saved.ID}); pw != "pw123" {
		t.Fatalf("passwordFor by ID = %q", pw)
	}

	if err := a.SetUIState(model.UIState{ProfileID: saved.ID, Table: "users", Tab: "sql"}); err != nil {
		t.Fatal(err)
	}
	state, err := a.GetUIState()
	if err != nil || state.ProfileID != saved.ID || state.Table != "users" || state.Tab != "sql" {
		t.Fatalf("state = %+v err=%v", state, err)
	}

	info, err := a.SecretStoreInfo()
	if err != nil || info.Backend == "" {
		t.Fatalf("SecretStoreInfo = %+v err=%v", info, err)
	}
}

func TestTestConnectionSQLite(t *testing.T) {
	a := testApp(t)
	path := filepath.Join(t.TempDir(), "x.db")
	// Create the file via a saved profile connection first.
	saved, err := a.SaveProfile(model.Profile{Name: "local", Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.ConnectProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if info.Driver != "sqlite" || info.ServerVersion == "" {
		t.Fatalf("session = %+v", info)
	}
	if err := a.Disconnect(info.ID); err != nil {
		t.Fatal(err)
	}
	// Connect touched last_used_at.
	profiles, _ := a.ListProfiles()
	if len(profiles) != 1 || profiles[0].LastUsedAt == "" {
		t.Fatalf("profiles after connect = %+v", profiles)
	}
	result, err := a.TestConnection(model.Profile{Driver: "sqlite", Path: path})
	if err != nil || !result.OK || result.Database != path {
		t.Fatalf("TestConnection = %+v err=%v", result, err)
	}
	if _, err := a.ParseConnectionURL("duckdb://x"); err == nil {
		t.Fatal("unsupported scheme accepted")
	}
}

func TestMapErrorPhase2(t *testing.T) {
	cases := map[string]string{
		"Error 1045: Access denied for user 'app'@'%'":         "auth_failed",
		"pq: password authentication failed for user \"app\"":  "auth_failed",
		"dial tcp 127.0.0.1:3306: connect: connection refused": "connect_failed",
		"dial tcp 10.0.0.1:5432: i/o timeout":                  "connect_timeout",
		"Error 1049: Unknown database 'shop'":                  "unknown_database",
		`pq: database "shop" does not exist`:                   "unknown_database",
		"x509: certificate signed by unknown authority":        "tls_failed",
		"pq: SSL is not enabled on the server":                 "tls_failed",
		"context deadline exceeded":                            "connect_timeout",
	}
	for msg, code := range cases {
		err := mapError(errors.New(msg))
		ae, ok := err.(*model.AppError)
		if !ok || ae.Code != code {
			t.Errorf("mapError(%q) = %v, want code %s", msg, err, code)
		}
		if ae != nil && (ae.Message == "" || strings.Contains(ae.Message, "1045")) {
			t.Errorf("mapError(%q) message not human: %q", msg, ae.Message)
		}
	}
}
