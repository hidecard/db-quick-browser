package migrations

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func dialect(t *testing.T, name string) drivers.Dialect {
	t.Helper()
	d, err := drivers.For(model.Profile{Driver: name})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func detail(name, typ, sqlText string, cols []model.ColumnInfo, idx []model.IndexInfo, fks []model.FKInfo) model.TableDetail {
	if idx == nil {
		idx = []model.IndexInfo{}
	}
	if fks == nil {
		fks = []model.FKInfo{}
	}
	return model.TableDetail{
		Table:   model.TableInfo{Name: name, Type: typ, SQL: sqlText},
		Columns: cols, Indexes: idx, ForeignKeys: fks,
	}
}

var (
	idCol    = model.ColumnInfo{Name: "id", Type: "INTEGER", PK: true, PKPosition: 1}
	emailCol = model.ColumnInfo{Name: "email", Type: "TEXT", NotNull: true}
	phoneCol = model.ColumnInfo{Name: "phone", Type: "TEXT"}
	legacy   = model.ColumnInfo{Name: "legacy", Type: "TEXT"}
)

// Diff detection: added/removed/modified tables, columns
// (type/null/default), indexes, FKs, view definition, PK, routines.
func TestDiffDetectionStudio(t *testing.T) {
	source := []model.TableDetail{
		detail("users", "table", "", []model.ColumnInfo{idCol, emailCol, phoneCol,
			{Name: "status", Type: "VARCHAR(20)", NotNull: true, HasDefault: true, DefaultValue: "'active'"}},
			[]model.IndexInfo{{Name: "idx_users_email", Unique: true, Columns: []string{"email"}}}, nil),
		detail("orders", "table", "", []model.ColumnInfo{idCol,
			{Name: "user_id", Type: "INTEGER", NotNull: true}}, nil,
			[]model.FKInfo{{ID: 0, FromColumn: "user_id", ToTable: "users", ToColumn: "id", OnDelete: "CASCADE"}}),
		detail("user_view", "view", "CREATE VIEW user_view AS SELECT id, email, phone FROM users",
			[]model.ColumnInfo{idCol, emailCol, phoneCol}, nil, nil),
	}
	target := []model.TableDetail{
		detail("users", "table", "", []model.ColumnInfo{idCol, emailCol, legacy,
			{Name: "status", Type: "VARCHAR(100)"}}, nil, nil),
		detail("orders", "table", "", []model.ColumnInfo{idCol,
			{Name: "user_id", Type: "INTEGER", NotNull: true}}, nil, nil),
		detail("user_view", "view", "CREATE VIEW user_view AS SELECT id, email FROM users",
			[]model.ColumnInfo{idCol, emailCol}, nil, nil),
		detail("old_table", "table", "", []model.ColumnInfo{idCol}, nil, nil),
	}
	diff := compare.DiffDetails(source, target, dialect(t, "sqlite"))
	if len(diff.TablesRemoved) != 1 || diff.TablesRemoved[0] != "old_table" {
		t.Fatalf("tablesRemoved = %v", diff.TablesRemoved)
	}
	byName := map[string]model.TableDiff{}
	for _, td := range diff.TablesChanged {
		byName[td.Name] = td
	}
	users := byName["users"]
	if len(users.ColumnsAdded) != 1 || users.ColumnsAdded[0].Name != "phone" ||
		len(users.ColumnsRemoved) != 1 || users.ColumnsRemoved[0].Name != "legacy" ||
		len(users.ColumnsChanged) != 1 || users.ColumnsChanged[0].Name != "status" ||
		!users.ColumnsChanged[0].SourceNotNull || !users.ColumnsChanged[0].HasSourceDflt ||
		len(users.IndexesAdded) != 1 {
		t.Fatalf("users diff = %+v", users)
	}
	if len(byName["orders"].ForeignKeysAdded) != 1 {
		t.Fatalf("orders fk diff = %+v", byName["orders"])
	}
	if !byName["user_view"].ViewChanged {
		t.Fatalf("view change not detected: %+v", byName["user_view"])
	}
	added, removed := compare.DiffRoutines(
		[]model.RoutineInfo{{Name: "calc_total", Kind: "function"}},
		[]model.RoutineInfo{{Name: "old_proc", Kind: "procedure"}})
	if len(added) != 1 || len(removed) != 1 {
		t.Fatalf("routine diff = %v %v", added, removed)
	}
	// PK change.
	pkDiff := compare.DiffDetails(
		[]model.TableDetail{detail("t", "table", "", []model.ColumnInfo{idCol, {Name: "b", Type: "INTEGER", PK: true, PKPosition: 2}}, nil, nil)},
		[]model.TableDetail{detail("t", "table", "", []model.ColumnInfo{idCol, {Name: "b", Type: "INTEGER"}}, nil, nil)},
		dialect(t, "sqlite"))
	if len(pkDiff.TablesChanged) != 1 || !pkDiff.TablesChanged[0].PKChanged {
		t.Fatalf("pk diff = %+v", pkDiff.TablesChanged)
	}
}

// Plan generation: order, destructive flags, manual marking,
// ignore keys, checksum stability.
func TestGeneratePlanUpDownChecksumIgnore(t *testing.T) {
	source := []model.TableDetail{
		detail("users", "table", "", []model.ColumnInfo{idCol, emailCol, phoneCol}, nil, nil),
		detail("orders", "table", "", []model.ColumnInfo{idCol,
			{Name: "user_id", Type: "INTEGER"}}, nil,
			[]model.FKInfo{{ID: 0, FromColumn: "user_id", ToTable: "users", ToColumn: "id"}}),
	}
	target := []model.TableDetail{
		detail("users", "table", "", []model.ColumnInfo{idCol, emailCol, legacy}, nil, nil),
	}
	plan := Generate(source, target, nil, nil, dialect(t, "sqlite"), "sync", "20261217000000_sync", nil)
	kinds := []string{}
	for _, c := range plan.Changes {
		kinds = append(kinds, c.Key)
	}
	joined := strings.Join(kinds, " ")
	for _, want := range []string{"table:+orders", "col:+users.phone", "col:-users.legacy"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("plan keys %v missing %s", kinds, want)
		}
	}
	if !plan.Destructive {
		t.Fatal("drop column must flag plan destructive")
	}
	if !strings.Contains(plan.UpSQL, "DROP COLUMN") || !strings.Contains(plan.DownSQL, "DROP TABLE IF EXISTS") {
		t.Fatalf("up/down sql:\n%s\n---\n%s", plan.UpSQL, plan.DownSQL)
	}
	if plan.Checksum != Checksum(plan.Version, plan.Name, plan.UpSQL, plan.DownSQL) {
		t.Fatal("checksum does not recompute")
	}
	again := Generate(source, target, nil, nil, dialect(t, "sqlite"), "sync", "20261217000000_sync", nil)
	if again.Checksum != plan.Checksum {
		t.Fatal("checksum not deterministic")
	}
	// Ignore the destructive drop.
	ignored := Generate(source, target, nil, nil, dialect(t, "sqlite"), "sync", "v2",
		[]string{"col:-users.legacy"})
	if ignored.Destructive || strings.Contains(ignored.UpSQL, "DROP COLUMN") {
		t.Fatalf("ignored change still planned: %+v", ignored.Changes)
	}
	// SQLite column type change is manual/irreversible, PG generates.
	src2 := []model.TableDetail{detail("t", "table", "", []model.ColumnInfo{
		{Name: "name", Type: "VARCHAR(20)", NotNull: true}}, nil, nil)}
	tgt2 := []model.TableDetail{detail("t", "table", "", []model.ColumnInfo{
		{Name: "name", Type: "VARCHAR(100)"}}, nil, nil)}
	sqlitePlan := Generate(src2, tgt2, nil, nil, dialect(t, "sqlite"), "x", "v", nil)
	if len(sqlitePlan.Changes) != 1 || !sqlitePlan.Changes[0].Manual || !sqlitePlan.Irreversible {
		t.Fatalf("sqlite type change = %+v", sqlitePlan.Changes)
	}
	pgPlan := Generate(src2, tgt2, nil, nil, dialect(t, "postgres"), "x", "v", nil)
	if !strings.Contains(pgPlan.UpSQL, "ALTER COLUMN") || !pgPlan.Destructive {
		t.Fatalf("pg narrowing plan = %s destructive=%v", pgPlan.UpSQL, pgPlan.Destructive)
	}
}

// Execute + rollback on a real SQLite database, failure rollback.
func TestExecuteRollbackRealSQLite(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL, legacy TEXT)`); err != nil {
		t.Fatal(err)
	}
	source := []model.TableDetail{
		detail("users", "table", "", []model.ColumnInfo{idCol, emailCol, phoneCol}, nil, nil),
		detail("orders", "table", "", []model.ColumnInfo{idCol}, nil, nil),
	}
	target := []model.TableDetail{
		detail("users", "table", "", []model.ColumnInfo{idCol, emailCol, legacy}, nil, nil),
	}
	plan := Generate(source, target, nil, nil, dialect(t, "sqlite"), "sync", "v1", nil)
	log, transactional, err := Execute(context.Background(), db, "sqlite", Statements(plan, "up"))
	if err != nil || !transactional {
		t.Fatalf("execute up: err=%v transactional=%v log=%v", err, transactional, log)
	}
	var phone int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='phone'`).Scan(&phone); err != nil || phone != 1 {
		t.Fatalf("phone column after up: %d %v", phone, err)
	}
	// Rollback restores legacy + drops orders/phone.
	if _, _, err := Execute(context.Background(), db, "sqlite", Statements(plan, "down")); err != nil {
		t.Fatal(err)
	}
	var legacyCount, orders int
	_ = db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='legacy'`).Scan(&legacyCount)
	_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='orders'`).Scan(&orders)
	if legacyCount != 1 || orders != 0 {
		t.Fatalf("after down: legacy=%d orders=%d", legacyCount, orders)
	}
	// Failure mid-run rolls back (transactional).
	_, _, err = Execute(context.Background(), db, "sqlite", []string{
		`CREATE TABLE t1 (id INTEGER)`, `CREATE TABLE t1 (id INTEGER)`})
	if err == nil {
		t.Fatal("expected failure")
	}
	var t1 int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='t1'`).Scan(&t1)
	if t1 != 0 {
		t.Fatal("failed transactional run left t1 behind")
	}
	if g := RecoveryGuidance("mysql", 2, 5, "snapshot #1"); !strings.Contains(g, "implicitly commits") {
		t.Fatalf("mysql recovery guidance = %q", g)
	}
	matrix := SupportMatrix()
	if len(matrix) != 5 || SupportFor("mysql").Mode != "implicit-commit" ||
		SupportFor("sqlserver").Mode != "partial" || !Transactional("postgres") {
		t.Fatalf("matrix = %+v", matrix)
	}
}
