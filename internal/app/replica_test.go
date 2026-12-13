package app

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func makeSQLiteFile(t *testing.T, path, marker string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`INSERT INTO users(id, name) VALUES (1, '` + marker + `')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
}

// Two-file live-ish routing: primary and replica hold different
// marker rows, so every assertion proves where the operation ran.
func TestReplicaRoutingSQLite(t *testing.T) {
	dir := t.TempDir()
	primaryPath := filepath.Join(dir, "primary.db")
	replicaPath := filepath.Join(dir, "replica.db")
	makeSQLiteFile(t, primaryPath, "primary-row")
	makeSQLiteFile(t, replicaPath, "replica-row")

	a := testApp(t)
	replica, err := a.SaveProfile(model.Profile{
		Name: "replica", Driver: "sqlite", Path: replicaPath})
	if err != nil {
		t.Fatal(err)
	}
	primary, err := a.SaveProfile(model.Profile{
		Name: "primary", Driver: "sqlite", Path: primaryPath,
		ReplicaProfileIDs: []int64{replica.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(primary.ReplicaProfileIDs) != 1 ||
		primary.ReplicaProfileIDs[0] != replica.ID {
		t.Fatalf("replica link not persisted: %+v", primary)
	}
	info, err := a.ConnectProfile(primary.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(info.ID)
	if info.ReplicaName != "replica" {
		t.Fatalf("session replica = %+v", info)
	}

	// Grid read -> replica.
	page, err := a.FetchPage(info.ID, model.PageRequest{
		Table: "users", Page: 1, PageSize: 10})
	if err != nil || len(page.Rows) != 1 ||
		page.Rows[0][1].Value != "replica-row" ||
		page.RoutedTo != "replica:replica" {
		t.Fatalf("grid page = %+v %v", page, err)
	}
	// SQL SELECT -> replica.
	res, err := a.RunQuery(info.ID, "SELECT name FROM users WHERE id = 1")
	if err != nil || res.Rows[0][0].Value != "replica-row" ||
		res.RoutedTo != "replica:replica" {
		t.Fatalf("select = %+v %v", res, err)
	}
	// EXPLAIN of SELECT -> replica; global search -> replica.
	plan, err := a.ExplainQuery(info.ID, "SELECT * FROM users", false)
	if err != nil || plan.RoutedTo != "replica:replica" {
		t.Fatalf("explain = %+v %v", plan, err)
	}
	search, err := a.GlobalSearch(model.GlobalSearchRequest{
		SessionID: info.ID, Term: "replica-row"})
	if err != nil || search.TotalHits != 1 ||
		search.RoutedTo != "replica:replica" {
		t.Fatalf("global search = %+v %v", search, err)
	}
	// Export -> replica.
	exportPath := filepath.Join(dir, "out.csv")
	exported, err := a.ExportData(info.ID, model.ExportRequest{
		Format: "csv", Scope: "filtered", Table: "users",
		Page: model.PageRequest{Table: "users"}, FilePath: exportPath})
	if err != nil || exported.RoutedTo != "replica:replica" {
		t.Fatalf("export = %+v %v", exported, err)
	}
	raw, err := os.ReadFile(exportPath)
	if err != nil || !strings.Contains(string(raw), "replica-row") {
		t.Fatalf("export content = %s %v", raw, err)
	}
	// Write -> primary only; replica row unchanged afterwards.
	if _, err := a.RunQuery(info.ID,
		"UPDATE users SET name = 'primary-updated' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	res, err = a.RunQuery(info.ID, "SELECT name FROM users WHERE id = 1")
	if err != nil || res.Rows[0][0].Value != "replica-row" {
		t.Fatalf("replica changed by primary write: %+v %v", res, err)
	}
	// DDL -> primary only.
	if _, err := a.RunQuery(info.ID,
		"CREATE TABLE primary_only (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	tables, err := a.ListTables(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tbl := range tables {
		if tbl.Name == "primary_only" {
			found = true
		}
	}
	if !found {
		t.Fatalf("DDL table missing on primary: %+v", tables)
	}
}

// Replica down at connect: session still opens on the primary,
// with a routing note, and reads run on the primary.
func TestReplicaFallbackAtConnect(t *testing.T) {
	dir := t.TempDir()
	primaryPath := filepath.Join(dir, "primary.db")
	makeSQLiteFile(t, primaryPath, "primary-row")
	a := testApp(t)
	replica, err := a.SaveProfile(model.Profile{
		Name: "gone-replica", Driver: "sqlite",
		Path: filepath.Join(dir, "missing.db")})
	if err != nil {
		t.Fatal(err)
	}
	primary, err := a.SaveProfile(model.Profile{
		Name: "primary", Driver: "sqlite", Path: primaryPath,
		ReplicaProfileIDs: []int64{replica.ID}})
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.ConnectProfile(primary.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(info.ID)
	if info.ReplicaName != "" || !strings.Contains(info.RoutingNote, "primary") {
		t.Fatalf("fallback session = %+v", info)
	}
	page, err := a.FetchPage(info.ID, model.PageRequest{
		Table: "users", Page: 1, PageSize: 10})
	if err != nil || page.Rows[0][1].Value != "primary-row" ||
		page.RoutedTo != "primary" {
		t.Fatalf("fallback page = %+v %v", page, err)
	}
}

func TestReplicaLinkValidation(t *testing.T) {
	a := testApp(t)
	saved, err := a.SaveProfile(model.Profile{
		Name: "p", Driver: "sqlite", Path: filepath.Join(t.TempDir(), "x.db")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveProfile(model.Profile{
		ID: saved.ID, Name: "p", Driver: "sqlite", Path: saved.Path,
		ReplicaProfileIDs: []int64{saved.ID}}); err == nil {
		t.Fatal("self-replica accepted")
	}
	if _, err := a.SaveProfile(model.Profile{
		Name: "r", Driver: "redis", Database: "0",
		ReplicaProfileIDs: []int64{saved.ID}}); err == nil {
		t.Fatal("redis replica link accepted")
	}
	// Duplicates are de-duplicated.
	updated, err := a.SaveProfile(model.Profile{
		ID: saved.ID, Name: "p", Driver: "sqlite", Path: saved.Path,
		ReplicaProfileIDs: []int64{999, 999}})
	if err != nil || len(updated.ReplicaProfileIDs) != 1 {
		t.Fatalf("dedupe = %+v %v", updated, err)
	}
}
