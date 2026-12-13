package app

import (
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestCrossDatabaseBindings(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.db")
	auxPath := filepath.Join(dir, "aux.db")
	makeSQLiteFile(t, mainPath, "main-row")
	makeSQLiteFile(t, auxPath, "aux-row")

	a := testApp(t)
	mainProfile, err := a.SaveProfile(model.Profile{
		Name: "main", Driver: "sqlite", Path: mainPath})
	if err != nil {
		t.Fatal(err)
	}
	auxProfile, err := a.SaveProfile(model.Profile{
		Name: "aux", Driver: "sqlite", Path: auxPath})
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.ConnectProfile(mainProfile.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(info.ID)

	attached, err := a.CrossAttach(info.ID, auxPath, "aux")
	if err != nil || len(attached) != 1 {
		t.Fatalf("attach = %+v %v", attached, err)
	}
	tables, err := a.CrossListTables(info.ID, "aux")
	if err != nil || len(tables) != 1 || tables[0].Name != "users" {
		t.Fatalf("aux tables = %+v %v", tables, err)
	}
	result, err := a.CrossRunQuery(info.ID,
		"SELECT m.name, x.name FROM main.users m JOIN aux.users x ON x.id = m.id")
	if err != nil || len(result.Rows) != 1 ||
		result.Rows[0][0].Value != "main-row" ||
		result.Rows[0][1].Value != "aux-row" {
		t.Fatalf("cross query = %+v %v", result, err)
	}
	if _, err := a.CrossDetach(info.ID, "aux"); err != nil {
		t.Fatal(err)
	}

	// Federated join: table on the left, SELECT on the right.
	joined, err := a.FederatedJoin(model.FederatedJoinRequest{
		Left:     model.FederatedSource{ProfileID: mainProfile.ID, Table: "users"},
		Right:    model.FederatedSource{ProfileID: auxProfile.ID, SQL: "SELECT id, name FROM users"},
		LeftKey:  "id",
		RightKey: "id",
		JoinType: "inner",
		Cap:      100,
	})
	if err != nil || len(joined.Rows) != 1 ||
		joined.Rows[0][1].Value != "main-row" ||
		joined.Rows[0][3].Value != "aux-row" {
		t.Fatalf("federated = %+v %v", joined, err)
	}
	csvText, err := a.CrossExportJoin(model.FederatedJoinRequest{
		Left:     model.FederatedSource{ProfileID: mainProfile.ID, Table: "users"},
		Right:    model.FederatedSource{ProfileID: auxProfile.ID, Table: "users"},
		LeftKey:  "id",
		RightKey: "id",
		JoinType: "left",
		Cap:      100,
	}, "csv")
	if err != nil || !strings.Contains(csvText, "main-row") {
		t.Fatalf("export = %q %v", csvText, err)
	}
	// Non-SELECT side rejected.
	if _, err := a.FederatedJoin(model.FederatedJoinRequest{
		Left:     model.FederatedSource{ProfileID: mainProfile.ID, SQL: "DELETE FROM users"},
		Right:    model.FederatedSource{ProfileID: auxProfile.ID, Table: "users"},
		LeftKey:  "id",
		RightKey: "id",
		JoinType: "inner",
	}); err == nil {
		t.Fatal("DELETE side accepted")
	}
	// Input cap exceeded is an honest error.
	if _, err := a.FederatedJoin(model.FederatedJoinRequest{
		Left:     model.FederatedSource{ProfileID: mainProfile.ID, SQL: "SELECT 1 AS id UNION ALL SELECT 2"},
		Right:    model.FederatedSource{ProfileID: auxProfile.ID, Table: "users"},
		LeftKey:  "id",
		RightKey: "id",
		JoinType: "inner",
		Cap:      1,
	}); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("cap error = %v", err)
	}
}
