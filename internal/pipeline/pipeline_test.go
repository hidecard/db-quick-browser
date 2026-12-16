package pipeline

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func openDB(t *testing.T) (*sql.DB, drivers.Dialect) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	d, err := drivers.For(model.Profile{Driver: "sqlite"})
	if err != nil {
		t.Fatal(err)
	}
	return db, d
}

func exec(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPipelineRunTableToTableWithTransformsValidationDedupe(t *testing.T) {
	db, d := openDB(t)
	exec(t, db,
		`CREATE TABLE src (id INTEGER, name TEXT, email TEXT, age TEXT)`,
		`INSERT INTO src VALUES (1,'  aung  ','AUNG@example.com','30'),
		 (2,'thiri','thiri@example.com','25'),
		 (3,'  aung  ','AUNG@example.com','30'),
		 (4,'','bad-email','200'),
		 (5,'zaw','zaw@example.com','notanumber')`,
		`CREATE TABLE dst (id INTEGER PRIMARY KEY, name TEXT, email TEXT, age INTEGER)`,
	)
	p := model.Pipeline{
		Name: "people", BatchSize: 2, OnValidationError: "skip",
		Source: model.PipelineEndpoint{Kind: "table", Table: "src"},
		Target: model.PipelineEndpoint{Kind: "table", Table: "dst"},
		Mappings: []model.PipelineMapping{
			{Source: "id", Target: "id", Type: "int"},
			{Source: "name", Target: "name", Transform: "trim | title"},
			{Source: "email", Target: "email", Transform: "trim | lower"},
			{Source: "age", Target: "age", Type: "int"},
		},
		Validations: []model.ValidationRule{
			{Column: "name", Kind: "required"},
			{Column: "email", Kind: "regex", Param: `^[^@\s]+@[^@\s]+\.[^@\s]+$`},
			{Column: "age", Kind: "range", Param: "0..120"},
		},
		Cleaning: model.PipelineCleaning{Trim: true, Dedupe: true, DedupeColumns: []string{"email"}},
	}
	ctx := context.Background()
	src, err := ReadTableSource(ctx, db, d, "src", p.Mappings)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := Preview(p, src, d)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Scanned != 5 || preview.Valid != 2 || preview.Invalid != 2 || preview.Duplicates != 1 {
		t.Fatalf("preview = %+v, want scanned5 valid2 invalid2 dup1", preview)
	}
	if !strings.Contains(preview.InsertSQL, "INSERT INTO") || strings.Contains(preview.InsertSQL, "aung") {
		t.Fatalf("insert preview must be parameterised/masked: %s", preview.InsertSQL)
	}
	if len(preview.TypeMapping) != 4 {
		t.Fatalf("type mapping rows = %d", len(preview.TypeMapping))
	}
	run := Run(ctx, p, src, db, d, false, &Control{}, nil)
	if run.Status != "ok" || run.Inserted != 2 || len(run.Batches) != 1 {
		t.Fatalf("run = %+v", run)
	}
	if count(t, db, "dst") != 2 {
		t.Fatalf("dst rows = %d", count(t, db, "dst"))
	}
	var name, email string
	var age int
	if err := db.QueryRow(`SELECT name, email, age FROM dst WHERE id=1`).Scan(&name, &email, &age); err != nil {
		t.Fatal(err)
	}
	if name != "Aung" || email != "aung@example.com" || age != 30 {
		t.Fatalf("transformed row = %q %q %d", name, email, age)
	}
}

func TestPipelineReadOnlyTargetRefusedAndValidationFailMode(t *testing.T) {
	db, d := openDB(t)
	exec(t, db, `CREATE TABLE dst (id INTEGER)`)
	p := model.Pipeline{
		Name: "x", OnValidationError: "fail",
		Source:   model.PipelineEndpoint{Kind: "file", FilePath: "in.csv"},
		Target:   model.PipelineEndpoint{Kind: "table", Table: "dst"},
		Mappings: []model.PipelineMapping{{Source: "id", Target: "id", Type: "int"}},
	}
	src := Source{Columns: []string{"id"}, Rows: [][]string{{"1"}, {"oops"}}, Nulls: [][]bool{{false}, {false}}}
	run := Run(context.Background(), p, src, db, d, true, nil, nil)
	if run.Status != "failed" || !strings.Contains(run.Error, "read-only") {
		t.Fatalf("read-only run = %+v", run)
	}
	run = Run(context.Background(), p, src, db, d, false, nil, nil)
	if run.Status != "failed" || count(t, db, "dst") != 0 {
		t.Fatalf("fail-mode run wrote rows: %+v count=%d", run, count(t, db, "dst"))
	}
}

func TestPipelineFailedBatchRetryExplicit(t *testing.T) {
	db, d := openDB(t)
	exec(t, db, `CREATE TABLE dst (id INTEGER PRIMARY KEY, name TEXT)`,
		`INSERT INTO dst VALUES (2,'existing')`)
	p := model.Pipeline{
		Name: "retry", BatchSize: 2,
		Source: model.PipelineEndpoint{Kind: "file", FilePath: "in.csv"},
		Target: model.PipelineEndpoint{Kind: "table", Table: "dst"},
		Mappings: []model.PipelineMapping{
			{Source: "id", Target: "id", Type: "int"},
			{Source: "name", Target: "name"},
		},
	}
	src := Source{
		Columns: []string{"id", "name"},
		Rows:    [][]string{{"1", "one"}, {"2", "clash"}, {"3", "three"}},
		Nulls:   [][]bool{{false, false}, {false, false}, {false, false}},
	}
	run := Run(context.Background(), p, src, db, d, false, nil, nil)
	if run.Status != "failed" || len(run.Batches) != 1 || run.Batches[0].Status != "failed" {
		t.Fatalf("run = %+v", run)
	}
	if count(t, db, "dst") != 1 {
		t.Fatalf("failed batch must roll back, dst=%d", count(t, db, "dst"))
	}
	// Fix the clash, then explicit retry inserts exactly the batch.
	exec(t, db, `DELETE FROM dst WHERE id=2`)
	batch, err := RetryBatch(context.Background(), p, run.Batches[0], db, d, false)
	if err != nil || batch.Status != "ok" || batch.Inserted != 2 {
		t.Fatalf("retry = %+v err=%v", batch, err)
	}
	if count(t, db, "dst") != 2 {
		t.Fatalf("dst after retry = %d (third row was never attempted)", count(t, db, "dst"))
	}
	// Read-only retry refused.
	if _, err := RetryBatch(context.Background(), p, run.Batches[0], db, d, true); err == nil {
		t.Fatal("read-only retry must be refused")
	}
}

func TestPipelineCancelAndPauseBetweenBatches(t *testing.T) {
	db, d := openDB(t)
	exec(t, db, `CREATE TABLE dst (id INTEGER)`)
	p := model.Pipeline{
		Name: "cancel", BatchSize: 1,
		Source:   model.PipelineEndpoint{Kind: "file", FilePath: "in.csv"},
		Target:   model.PipelineEndpoint{Kind: "table", Table: "dst"},
		Mappings: []model.PipelineMapping{{Source: "id", Target: "id", Type: "int"}},
	}
	src := Source{Columns: []string{"id"}, Rows: [][]string{{"1"}, {"2"}, {"3"}},
		Nulls: [][]bool{{false}, {false}, {false}}}

	control := &Control{}
	control.Cancel()
	run := Run(context.Background(), p, src, db, d, false, control, nil)
	if run.Status != "cancelled" || count(t, db, "dst") != 0 {
		t.Fatalf("cancelled run = %+v count=%d", run, count(t, db, "dst"))
	}

	// Pause blocks between batches until resumed.
	control = &Control{}
	control.Pause()
	done := make(chan model.PipelineRun, 1)
	go func() { done <- Run(context.Background(), p, src, db, d, false, control, nil) }()
	select {
	case <-done:
		t.Fatal("paused pipeline finished without resume")
	case <-time.After(150 * time.Millisecond):
	}
	if count(t, db, "dst") != 0 {
		t.Fatal("paused pipeline wrote rows")
	}
	control.Resume()
	select {
	case run := <-done:
		if run.Status != "ok" || run.Inserted != 3 {
			t.Fatalf("resumed run = %+v", run)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("resumed pipeline did not finish")
	}
}

func TestPipelineFileSourcesCSVJSONSQLDumpAndFileTarget(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "in.csv")
	if err := os.WriteFile(csvPath, []byte("id,name\n1,Aung\n2,Thiri\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	src, err := ReadFileSource(model.PipelineEndpoint{Kind: "file", FilePath: csvPath})
	if err != nil || len(src.Rows) != 2 || src.Columns[1] != "name" {
		t.Fatalf("csv source = %+v err=%v", src, err)
	}
	jsonPath := filepath.Join(dir, "in.json")
	if err := os.WriteFile(jsonPath, []byte(`[{"id":1,"name":"Aung"},{"id":2,"name":null}]`), 0o640); err != nil {
		t.Fatal(err)
	}
	src, err = ReadFileSource(model.PipelineEndpoint{Kind: "file", FilePath: jsonPath})
	if err != nil || len(src.Rows) != 2 || !src.Nulls[1][1] {
		t.Fatalf("json source = %+v err=%v", src, err)
	}
	dumpPath := filepath.Join(dir, "dump.sql")
	dump := "-- comment\nCREATE TABLE people (id INTEGER, name TEXT);\n" +
		"INSERT INTO people (id, name) VALUES (1, 'Aung ''the dev'''), (2, NULL), (3, 'semi;colon');\n"
	if err := os.WriteFile(dumpPath, []byte(dump), 0o640); err != nil {
		t.Fatal(err)
	}
	src, err = ReadFileSource(model.PipelineEndpoint{Kind: "file", FilePath: dumpPath})
	if err != nil || len(src.Rows) != 3 || src.Rows[0][1] != "Aung 'the dev'" || !src.Nulls[1][1] || src.Rows[2][1] != "semi;colon" {
		t.Fatalf("sql dump source = %+v err=%v", src, err)
	}
	if !strings.Contains(src.Note, "ignored") {
		t.Fatalf("dump note should count ignored DDL: %q", src.Note)
	}
	// File target (CSV) via Run.
	db, d := openDB(t)
	outPath := filepath.Join(dir, "out.csv")
	p := model.Pipeline{
		Name:   "to-file",
		Source: model.PipelineEndpoint{Kind: "file", FilePath: csvPath},
		Target: model.PipelineEndpoint{Kind: "file", FilePath: outPath},
		Mappings: []model.PipelineMapping{
			{Source: "id", Target: "id", Type: "int"},
			{Source: "name", Target: "name", Transform: "upper"},
		},
	}
	src, _ = ReadFileSource(p.Source)
	run := Run(context.Background(), p, src, db, d, false, nil, nil)
	data, err := os.ReadFile(outPath)
	if run.Status != "ok" || err != nil || !strings.Contains(string(data), "AUNG") {
		t.Fatalf("file target run=%+v data=%s err=%v", run, data, err)
	}
}

func TestValidationRulesAndTypeMapping(t *testing.T) {
	rules := []struct {
		rule  model.ValidationRule
		value string
		ok    bool
	}{
		{model.ValidationRule{Column: "c", Kind: "required"}, "", false},
		{model.ValidationRule{Column: "c", Kind: "required"}, "x", true},
		{model.ValidationRule{Column: "c", Kind: "length", Param: "2..4"}, "abcde", false},
		{model.ValidationRule{Column: "c", Kind: "enum", Param: "a,b"}, "c", false},
		{model.ValidationRule{Column: "c", Kind: "enum", Param: "a,b"}, "b", true},
		{model.ValidationRule{Column: "c", Kind: "type", Param: "int"}, "12x", false},
		{model.ValidationRule{Column: "c", Kind: "range", Param: "1..10"}, "11", false},
	}
	for _, tc := range rules {
		msg := checkRule(tc.rule, tc.value, false, map[string]bool{})
		if (msg == "") != tc.ok {
			t.Errorf("rule %+v value %q msg=%q want ok=%v", tc.rule, tc.value, msg, tc.ok)
		}
	}
	seen := map[string]bool{}
	rule := model.ValidationRule{Column: "c", Kind: "unique"}
	if checkRule(rule, "a", false, seen) != "" || checkRule(rule, "a", false, seen) == "" {
		t.Fatal("unique rule must flag the second occurrence")
	}
	if typ, _ := MapType("VARCHAR(255)", "postgres"); typ != "text" {
		t.Fatalf("varchar maps to %s", typ)
	}
	if typ, note := MapType("DECIMAL(10,2)", "sqlite"); typ != "real" || note == "" {
		t.Fatalf("decimal maps to %s note %q", typ, note)
	}
	if typ, _ := MapType("TIMESTAMP", "mysql"); typ != "date" {
		t.Fatalf("timestamp maps to %s", typ)
	}
	// Invalid definitions are refused with clear errors.
	bad := model.Pipeline{Name: "x",
		Source:   model.PipelineEndpoint{Kind: "table", Table: "a"},
		Target:   model.PipelineEndpoint{Kind: "table", Table: "b"},
		Mappings: []model.PipelineMapping{{Source: "a", Target: "b", Transform: "nope"}}}
	if err := Validate(bad); err == nil {
		t.Fatal("unknown transform must fail validation")
	}
}
