package app

import (
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

// Studio Phase 2/3: favourites + duplicate (secret copied in store,
// never exposed), pool status, SQLite routines (triggers only),
// bound parameters, per-tab transactions with rollback/commit,
// read-only transaction refusal and auto-rollback on disconnect.

func studioSQLiteProfile(t *testing.T, a *App, name string, readOnly bool) model.Profile {
	t.Helper()
	saved, err := a.SaveProfile(model.Profile{
		Name: name, Driver: "sqlite",
		Path:     filepath.Join(t.TempDir(), name+".db"),
		ReadOnly: readOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestStudioFavouriteAndDuplicate(t *testing.T) {
	a := testApp(t)
	saved, err := a.SaveProfile(model.Profile{
		Name: "shop", Driver: "mysql", Host: "127.0.0.1", Port: 3306,
		Database: "shop", Username: "app", Password: "pw123",
		Group: "EasyZay", Favourite: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Favourite {
		t.Fatal("favourite not persisted on save")
	}
	updated, err := a.SetProfileFavourite(saved.ID, false)
	if err != nil || updated.Favourite {
		t.Fatalf("unfavourite = %+v err=%v", updated, err)
	}
	if _, err := a.SetProfileFavourite(saved.ID, true); err != nil {
		t.Fatal(err)
	}

	dup, err := a.DuplicateProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID == saved.ID || dup.Name != "shop copy" || dup.Favourite {
		t.Fatalf("duplicate = %+v", dup)
	}
	if dup.Password != "" || !dup.HasPassword || dup.SecretRef == "" || dup.SecretRef == saved.SecretRef {
		t.Fatalf("duplicate secret handling = %+v", dup)
	}
	if pw := a.storedSecret(dup); pw != "pw123" {
		t.Fatalf("duplicated secret = %q", pw)
	}
	dup2, err := a.DuplicateProfile(saved.ID)
	if err != nil || dup2.Name != "shop copy 2" {
		t.Fatalf("second duplicate = %+v err=%v", dup2, err)
	}
	// Deleting the original must not delete the copy's secret.
	if err := a.DeleteProfile(saved.ID); err != nil {
		t.Fatal(err)
	}
	if pw := a.storedSecret(dup); pw != "pw123" {
		t.Fatalf("copy secret after original delete = %q", pw)
	}
}

func TestStudioTxParamsPoolRoutines(t *testing.T) {
	a := testApp(t)
	profile := studioSQLiteProfile(t, a, "studio", false)
	session, err := a.ConnectProfile(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(session.ID)

	// Last-test outcome recorded on connect.
	profiles, _ := a.ListProfiles()
	if len(profiles) != 1 || !profiles[0].LastTestOK || profiles[0].LastTestAt == "" {
		t.Fatalf("last test not recorded: %+v", profiles)
	}

	pool, err := a.GetPoolStatus(session.ID)
	if err != nil || !pool.Supported || pool.Open < 1 {
		t.Fatalf("pool = %+v err=%v", pool, err)
	}
	if pool, _ := a.GetPoolStatus("nope"); pool.Supported {
		t.Fatalf("unknown session pool must be honest n/a: %+v", pool)
	}

	run := func(tab, sql string, params []model.ParamValue) []model.StatementResult {
		t.Helper()
		out, err := a.RunQueryTabParams(session.ID, tab, sql, params, 0)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := run("tab-1", "CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)", nil)
	if out[0].Error != "" {
		t.Fatalf("create: %s", out[0].Error)
	}
	// Trigger DDL via single-statement RunQuery (tab splitter splits
	// on the body's semicolon — pre-existing splitter behaviour).
	if _, err := a.RunQuery(session.ID,
		"CREATE TRIGGER trg_items AFTER INSERT ON items BEGIN SELECT 1; END"); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	routines, err := a.ListRoutines(session.ID)
	if err != nil || !routines.Supported || len(routines.Routines) != 1 ||
		routines.Routines[0].Kind != "trigger" || routines.Routines[0].Table != "items" ||
		!strings.Contains(routines.Note, "triggers only") {
		t.Fatalf("routines = %+v err=%v", routines, err)
	}
	props, err := a.GetObjectProperties(session.ID, "items")
	if err != nil || len(props.Detail.Columns) != 2 || props.SizeNote == "" {
		t.Fatalf("properties = %+v err=%v", props, err)
	}

	// Bound parameters: the injection string is data, not code.
	evil := "x'); DROP TABLE items; --"
	out = run("tab-1", "INSERT INTO items (name) VALUES (:name)",
		[]model.ParamValue{{Name: "name", Type: "text", Value: evil}})
	if out[0].Error != "" {
		t.Fatalf("param insert: %s", out[0].Error)
	}
	out = run("tab-1", "SELECT name FROM items WHERE id = ?",
		[]model.ParamValue{{Position: 1, Type: "number", Value: "1"}})
	if out[0].Error != "" || len(out[0].Result.Rows) != 1 ||
		out[0].Result.Rows[0][0].Value != evil {
		t.Fatalf("param select = %+v", out)
	}
	// History/audit never contain the bound value.
	history, _ := a.ListHistory(20)
	for _, h := range history {
		if strings.Contains(h.SQL, "DROP TABLE items; --") && !strings.Contains(h.SQL, ":name") {
			t.Fatalf("bound value leaked into history: %s", h.SQL)
		}
	}
	audit, _ := a.ListAudit(20)
	foundMutation := false
	for _, e := range audit {
		if strings.Contains(e.SQLPreview, evil) {
			t.Fatalf("bound value leaked into audit: %s", e.SQLPreview)
		}
		if e.Kind == "insert" && e.Table == "items" {
			foundMutation = true
		}
	}
	if !foundMutation {
		t.Fatalf("mutation audit entry missing: %+v", audit)
	}

	// Transaction: insert then rollback -> row gone; state per tab.
	state, err := a.BeginTransaction(session.ID, "tab-1")
	if err != nil || !state.Active || state.ProfileName != "studio" {
		t.Fatalf("begin = %+v err=%v", state, err)
	}
	if _, err := a.BeginTransaction(session.ID, "tab-1"); err == nil {
		t.Fatal("double begin must error")
	}
	other, _ := a.GetTransactionState(session.ID, "tab-2")
	if other.Active {
		t.Fatal("transaction state leaked to another tab")
	}
	out = run("tab-1", "INSERT INTO items (name) VALUES ('in-tx')", nil)
	if out[0].Error != "" || out[0].Result.RoutedTo != "transaction" {
		t.Fatalf("tx insert = %+v", out)
	}
	state, err = a.RollbackTransaction(session.ID, "tab-1")
	if err != nil || state.Active {
		t.Fatalf("rollback = %+v err=%v", state, err)
	}
	out = run("tab-1", "SELECT COUNT(*) FROM items WHERE name = 'in-tx'", nil)
	if out[0].Result.Rows[0][0].Value != "0" {
		t.Fatalf("rollback did not undo: %+v", out)
	}

	// Commit path + auto-rollback on disconnect.
	if _, err := a.BeginTransaction(session.ID, "tab-1"); err != nil {
		t.Fatal(err)
	}
	run("tab-1", "INSERT INTO items (name) VALUES ('committed')", nil)
	if _, err := a.CommitTransaction(session.ID, "tab-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.BeginTransaction(session.ID, "tab-1"); err != nil {
		t.Fatal(err)
	}
	run("tab-1", "INSERT INTO items (name) VALUES ('doomed')", nil)
	if err := a.Disconnect(session.ID); err != nil {
		t.Fatal(err)
	}
	session2, err := a.ConnectProfile(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(session2.ID)
	out, err = a.RunQueryTab(session2.ID, "tab-9",
		"SELECT name FROM items ORDER BY id")
	if err != nil || len(out[0].Result.Rows) != 2 {
		t.Fatalf("after disconnect rows = %+v err=%v", out, err)
	}
}

func TestStudioReadOnlyCannotBeginTransaction(t *testing.T) {
	a := testApp(t)
	rw := studioSQLiteProfile(t, a, "ro-src", false)
	session, err := a.ConnectProfile(rw.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQueryTab(session.ID, "t", "CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	a.Disconnect(session.ID)

	ro, err := a.SaveProfile(model.Profile{
		Name: "ro", Driver: "sqlite", Path: rw.Path, ReadOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	roSession, err := a.ConnectProfile(ro.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(roSession.ID)
	if _, err := a.BeginTransaction(roSession.ID, "tab-1"); err == nil ||
		!strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only begin must be refused, err=%v", err)
	}
	// Parameterised SELECT still works read-only; mutation rejected.
	out, err := a.RunQueryTabParams(roSession.ID, "tab-1",
		"SELECT * FROM t WHERE id = :id",
		[]model.ParamValue{{Name: "id", Type: "number", Value: "1"}}, 0)
	if err != nil || out[0].Error != "" {
		t.Fatalf("ro param select = %+v err=%v", out, err)
	}
	out, _ = a.RunQueryTabParams(roSession.ID, "tab-1",
		"INSERT INTO t VALUES (:id)",
		[]model.ParamValue{{Name: "id", Type: "number", Value: "1"}}, 0)
	if out[0].Error == "" {
		t.Fatal("read-only mutation via params must be rejected")
	}
}
