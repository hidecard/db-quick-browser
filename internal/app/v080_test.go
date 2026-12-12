package app

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestDiffQueryResultsSQLite(t *testing.T) {
	a := testApp(t)
	src := connectSQLiteFixture(t, a, false)
	tgt := connectSQLiteFixture(t, a, true) // read-only target still diffs

	// Same session, two queries.
	res, err := a.DiffQueryResults(model.QueryDiffRequest{
		SourceSession: src,
		SourceSQL:     "SELECT id, name FROM users WHERE id <= 3",
		TargetSession: src,
		TargetSQL:     "SELECT id, name FROM users WHERE id >= 2",
		KeyColumns:    []string{"id"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 || res.Removed != 1 || res.Changed != 0 || res.Unchanged != 2 {
		t.Fatalf("same-session diff = %+v", res)
	}

	// Different connections: change target data via a writable
	// session on the same fixture file is not possible here (each
	// fixture is its own file), so diff with a computed column.
	res, err = a.DiffQueryResults(model.QueryDiffRequest{
		SourceSession: src,
		SourceSQL:     "SELECT id, name, balance FROM users",
		TargetSession: tgt,
		TargetSQL:     "SELECT id, name, balance * 2 AS balance FROM users WHERE id != 4",
		KeyColumns:    []string{"id"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// id 1,3 balance doubled (changed), id 2 balance 0 (unchanged),
	// id 4 only in source (added).
	if res.Added != 1 || res.Removed != 0 || res.Changed != 2 || res.Unchanged != 1 {
		t.Fatalf("cross-session diff = %+v rows=%+v", res, res.Rows)
	}
	if res.SourceScanned != 4 || res.TargetScanned != 3 || res.Truncated {
		t.Fatalf("scanned = %+v", res)
	}

	// Limit truncation is reported.
	res, err = a.DiffQueryResults(model.QueryDiffRequest{
		SourceSession: src, SourceSQL: "SELECT id FROM users",
		TargetSession: tgt, TargetSQL: "SELECT id FROM users",
		KeyColumns: []string{"id"}, Limit: 2,
	})
	if err != nil || !res.Truncated || res.SourceScanned != 2 {
		t.Fatalf("truncated diff = %+v err=%v", res, err)
	}

	// Mutations and multi-statements are refused on either side,
	// even on the writable session.
	for _, req := range []model.QueryDiffRequest{
		{SourceSession: src, SourceSQL: "DELETE FROM users",
			TargetSession: tgt, TargetSQL: "SELECT id FROM users",
			KeyColumns: []string{"id"}},
		{SourceSession: src, SourceSQL: "SELECT id FROM users",
			TargetSession: src, TargetSQL: "UPDATE users SET name='x'",
			KeyColumns: []string{"id"}},
		{SourceSession: src, SourceSQL: "SELECT id FROM users; SELECT id FROM orgs",
			TargetSession: tgt, TargetSQL: "SELECT id FROM users",
			KeyColumns: []string{"id"}},
		{SourceSession: src, SourceSQL: "SELECT id FROM users",
			TargetSession: tgt, TargetSQL: "SELECT id FROM users"},
		{SourceSession: src, SourceSQL: "SELECT id FROM users",
			TargetSession: tgt, TargetSQL: "SELECT id FROM users",
			KeyColumns: []string{"nope"}},
	} {
		if _, err := a.DiffQueryResults(req); err == nil {
			t.Errorf("diff accepted %+v", req)
		}
	}
	// Duplicate keys are a clear error, not a silent collapse.
	_, err = a.DiffQueryResults(model.QueryDiffRequest{
		SourceSession: src, SourceSQL: "SELECT org_id AS id, name FROM users WHERE org_id IS NOT NULL",
		TargetSession: tgt, TargetSQL: "SELECT id, name FROM users",
		KeyColumns: []string{"id"},
	})
	if err == nil || !strings.Contains(err.Error(), "not unique") {
		t.Fatalf("duplicate key err = %v", err)
	}
}

func TestBuildVisualQueryBinding(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, true)
	req := model.QueryBuilderRequest{
		Table:   "users",
		Columns: []model.QBColumn{{Column: "id"}, {Column: "name"}},
		Where: []model.QBCondition{{Column: "name", Operator: "contains",
			Value: model.QBValue{Kind: "text", Value: "Arkar"}}},
		Limit: 10,
	}
	// Session binding takes the dialect from the session.
	result, err := a.BuildVisualQueryForSession(sessionID, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.Dialect != "sqlite" ||
		!strings.Contains(result.SQL, `FROM "users"`) {
		t.Fatalf("result = %+v", result)
	}
	// Generated SQL runs through the normal guarded runner, even
	// on the read-only session.
	queryResult, err := a.RunQuery(sessionID, result.SQL)
	if err != nil || queryResult.RowsReturned != 1 {
		t.Fatalf("run generated = %+v err=%v", queryResult, err)
	}
	if _, err := a.BuildVisualQuery(model.QueryBuilderRequest{
		Dialect: "oracle", Table: "users"}); err == nil {
		t.Fatal("bad dialect accepted")
	}
}
