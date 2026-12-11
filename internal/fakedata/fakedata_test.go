package fakedata

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
)

func TestInferGenerator(t *testing.T) {
	cases := []struct {
		col  model.ColumnInfo
		want string
	}{
		{model.ColumnInfo{Name: "id", Type: "INTEGER", PK: true}, GenSkip},
		{model.ColumnInfo{Name: "id", Type: "bigint", DefaultValue: "nextval('t_id_seq'::regclass)", HasDefault: true}, GenSkip},
		{model.ColumnInfo{Name: "name", Type: "varchar(100)"}, GenName},
		{model.ColumnInfo{Name: "full_name", Type: "text"}, GenName},
		{model.ColumnInfo{Name: "email", Type: "varchar(255)"}, GenEmail},
		{model.ColumnInfo{Name: "contact_email", Type: "text"}, GenEmail},
		{model.ColumnInfo{Name: "phone", Type: "varchar(20)"}, GenPhone},
		{model.ColumnInfo{Name: "mobile_number", Type: "text"}, GenPhone},
		{model.ColumnInfo{Name: "city", Type: "varchar(50)"}, GenCity},
		{model.ColumnInfo{Name: "company_name", Type: "varchar(100)"}, GenCompany},
		{model.ColumnInfo{Name: "description", Type: "text"}, GenLorem},
		{model.ColumnInfo{Name: "notes", Type: "varchar(255)"}, GenLorem},
		{model.ColumnInfo{Name: "age", Type: "integer"}, GenInt},
		{model.ColumnInfo{Name: "quantity", Type: "bigint"}, GenInt},
		{model.ColumnInfo{Name: "price", Type: "decimal(10,2)"}, GenMoney},
		{model.ColumnInfo{Name: "total_amount", Type: "numeric(12,2)"}, GenMoney},
		{model.ColumnInfo{Name: "weight", Type: "decimal(8,3)"}, GenDecimal},
		{model.ColumnInfo{Name: "score", Type: "double precision"}, GenFloat},
		{model.ColumnInfo{Name: "birth_date", Type: "date"}, GenDate},
		{model.ColumnInfo{Name: "created_at", Type: "timestamp without time zone"}, GenDatetime},
		{model.ColumnInfo{Name: "updated_at", Type: "datetime"}, GenDatetime},
		{model.ColumnInfo{Name: "is_active", Type: "boolean"}, GenBool},
		{model.ColumnInfo{Name: "enabled", Type: "tinyint(1)"}, GenBool},
		{model.ColumnInfo{Name: "token", Type: "uuid"}, GenUUID},
		{model.ColumnInfo{Name: "status", Type: "enum('active','pending','closed')"}, GenEnum},
		{model.ColumnInfo{Name: "code", Type: "varchar(20)"}, GenText},
		{model.ColumnInfo{Name: "meta", Type: "jsonb"}, GenText},
		{model.ColumnInfo{Name: "avatar", Type: "blob"}, GenSkip},
		{model.ColumnInfo{Name: "payload", Type: "bytea"}, GenSkip},
	}
	for _, tc := range cases {
		if got := InferGenerator(tc.col); got != tc.want {
			t.Errorf("InferGenerator(%s %s) = %q, want %q",
				tc.col.Name, tc.col.Type, got, tc.want)
		}
	}
	if values := parseMySQLEnum("enum('a','b''c','d')"); !reflect.DeepEqual(
		values, []string{"a", "b'c", "d"}) {
		t.Fatalf("enum values = %v", values)
	}
}

func openFakeDB(t *testing.T) (*sql.DB, *schema.Service) {
	t.Helper()
	db, err := drivers.SQLite{}.Open(model.Profile{
		Driver: "sqlite", Path: filepath.Join(t.TempDir(), "fake.db"),
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL, city TEXT)`,
		`INSERT INTO authors (name, city) VALUES ('Aye Chan','Yangon'), ('Bo Bo','Mandalay'), ('Su Su','Bago')`,
		`CREATE TABLE books (
			id INTEGER PRIMARY KEY,
			author_id INTEGER NOT NULL REFERENCES authors(id),
			title TEXT NOT NULL,
			price DECIMAL(10,2),
			status TEXT,
			published_on DATE,
			is_available BOOLEAN
		)`,
		`CREATE TABLE users (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			email TEXT NOT NULL UNIQUE,
			phone TEXT,
			city TEXT,
			company_name TEXT,
			bio TEXT,
			age INTEGER,
			uuid TEXT UNIQUE,
			created_at DATETIME
		)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	return db, schema.New(drivers.SQLite{}, db)
}

func describe(t *testing.T, svc *schema.Service, table string) model.TableDetail {
	t.Helper()
	detail, err := svc.Describe(context.Background(), table)
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

func TestPreviewDeterminismAndPlans(t *testing.T) {
	db, svc := openFakeDB(t)
	detail := describe(t, svc, "users")
	req := model.FakeRequest{Table: "users", Count: 100, Seed: 42}
	first, err := Preview(context.Background(), db, drivers.SQLite{}, detail, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Preview(context.Background(), db, drivers.SQLite{}, detail, req)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same seed previews differ:\n%+v\n%+v", first, second)
	}
	if len(first.Rows) != 10 || len(first.Plans) != len(detail.Columns) {
		t.Fatalf("preview = %+v", first)
	}
	plans := map[string]string{}
	for _, plan := range first.Plans {
		plans[plan.Column] = plan.Generator
	}
	want := map[string]string{
		"id": GenSkip, "name": GenName, "email": GenEmail,
		"phone": GenPhone, "city": GenCity, "company_name": GenCompany,
		"bio": GenLorem, "age": GenInt, "uuid": GenUUID,
		"created_at": GenDatetime,
	}
	if !reflect.DeepEqual(plans, want) {
		t.Fatalf("plans = %v, want %v", plans, want)
	}
	// Skipped PK previews blank; unique emails all distinct.
	emails := map[string]bool{}
	for _, row := range first.Rows {
		if row[0] != "" {
			t.Fatalf("skipped id preview = %q", row[0])
		}
		if emails[row[2]] {
			t.Fatalf("duplicate unique email %q", row[2])
		}
		emails[row[2]] = true
	}
	// A different seed gives different rows.
	other, err := Preview(context.Background(), db, drivers.SQLite{}, detail,
		model.FakeRequest{Table: "users", Count: 100, Seed: 43})
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(first.Rows, other.Rows) {
		t.Fatal("different seeds produced identical rows")
	}
	// Count 0 preview still shows 10 rows.
	zero, err := Preview(context.Background(), db, drivers.SQLite{}, detail,
		model.FakeRequest{Table: "users", Seed: 42})
	if err != nil || len(zero.Rows) != 10 {
		t.Fatalf("zero-count preview = %d rows err=%v", len(zero.Rows), err)
	}
}

func TestGenerateInsertRoundTripAndFKSampling(t *testing.T) {
	db, svc := openFakeDB(t)
	detail := describe(t, svc, "books")
	req := model.FakeRequest{
		Table: "books", Count: 50, Seed: 7,
		Columns: []model.FakeColumnPlan{
			{Column: "status", Generator: GenEnum,
				EnumValues: []string{"draft", "published"}},
		},
	}
	preview, err := Preview(context.Background(), db, drivers.SQLite{}, detail, req)
	if err != nil {
		t.Fatal(err)
	}
	plans := map[string]model.FakeColumnPlan{}
	for _, plan := range preview.Plans {
		plans[plan.Column] = plan
	}
	if plans["author_id"].Generator != GenFK {
		t.Fatalf("author_id plan = %+v, want fk", plans["author_id"])
	}
	if plans["id"].Generator != GenSkip || plans["price"].Generator != GenMoney {
		t.Fatalf("plans = %v", plans)
	}

	var progress [][2]int
	result, err := Generate(context.Background(), db, drivers.SQLite{}, detail,
		req, false, func(done, total int) {
			progress = append(progress, [2]int{done, total})
		})
	if err != nil {
		t.Fatal(err)
	}
	if result.Inserted != 50 {
		t.Fatalf("result = %+v", result)
	}
	if len(progress) == 0 || progress[len(progress)-1] != [2]int{50, 50} {
		t.Fatalf("progress = %v", progress)
	}
	// Every FK value references a real author; statuses are enum values.
	var badFK, badStatus, total int
	err = db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM books WHERE author_id NOT IN (SELECT id FROM authors)),
		(SELECT COUNT(*) FROM books WHERE status NOT IN ('draft','published')),
		(SELECT COUNT(*) FROM books)`).Scan(&badFK, &badStatus, &total)
	if err != nil {
		t.Fatal(err)
	}
	if badFK != 0 || badStatus != 0 || total != 50 {
		t.Fatalf("badFK=%d badStatus=%d total=%d", badFK, badStatus, total)
	}
	// Preview rows are the first inserted rows (same seed/plans).
	rows, err := db.Query(`SELECT title FROM books ORDER BY id LIMIT 10`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	titleIdx := 2 // id, author_id, title, ...
	i := 0
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			t.Fatal(err)
		}
		if title != preview.Rows[i][titleIdx] {
			t.Fatalf("row %d title = %q, preview %q", i, title, preview.Rows[i][titleIdx])
		}
		i++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateUniqueEmailsAndUUIDs(t *testing.T) {
	db, svc := openFakeDB(t)
	detail := describe(t, svc, "users")
	result, err := Generate(context.Background(), db, drivers.SQLite{}, detail,
		model.FakeRequest{Table: "users", Count: 300, Seed: 99}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Inserted != 300 {
		t.Fatalf("result = %+v", result)
	}
	var distinctEmails, distinctUUIDs int
	err = db.QueryRow(`SELECT COUNT(DISTINCT email), COUNT(DISTINCT uuid) FROM users`).
		Scan(&distinctEmails, &distinctUUIDs)
	if err != nil {
		t.Fatal(err)
	}
	if distinctEmails != 300 || distinctUUIDs != 300 {
		t.Fatalf("distinct email=%d uuid=%d", distinctEmails, distinctUUIDs)
	}
}

func TestGenerateReadOnlyCapAndValidation(t *testing.T) {
	db, svc := openFakeDB(t)
	detail := describe(t, svc, "users")
	ctx := context.Background()
	d := drivers.SQLite{}

	if _, err := Generate(ctx, db, d, detail,
		model.FakeRequest{Table: "users", Count: 10, Seed: 1}, true, nil); err == nil ||
		!strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only generate err = %v", err)
	}
	for _, count := range []int{0, -1, MaxCount + 1} {
		if _, err := Generate(ctx, db, d, detail,
			model.FakeRequest{Table: "users", Count: count, Seed: 1},
			false, nil); err == nil {
			t.Errorf("count %d accepted", count)
		}
	}
	if _, err := Preview(ctx, db, d, detail,
		model.FakeRequest{Table: "users", Count: MaxCount + 1}); err == nil {
		t.Error("preview over cap accepted")
	}
	if _, err := Preview(ctx, db, d, detail, model.FakeRequest{
		Table: "users", Count: 10,
		Columns: []model.FakeColumnPlan{{Column: "nope", Generator: GenText}},
	}); err == nil || !strings.Contains(err.Error(), "Unknown column") {
		t.Fatalf("unknown column err = %v", err)
	}
	if _, err := Preview(ctx, db, d, detail, model.FakeRequest{
		Table: "users", Count: 10,
		Columns: []model.FakeColumnPlan{{Column: "name", Generator: "banana"}},
	}); err == nil || !strings.Contains(err.Error(), "Unknown generator") {
		t.Fatalf("unknown generator err = %v", err)
	}
	// Nothing was inserted by the rejected calls.
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("users = %d err=%v", count, err)
	}
}

func TestFKEmptyParentAndEnumDistinctSampling(t *testing.T) {
	db, svc := openFakeDB(t)
	ctx := context.Background()
	d := drivers.SQLite{}
	if _, err := db.Exec(`CREATE TABLE orphan (
		id INTEGER PRIMARY KEY,
		author_id INTEGER REFERENCES authors(id))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM authors`); err != nil {
		t.Fatal(err)
	}
	svc.Invalidate()
	detail := describe(t, svc, "orphan")
	_, err := Preview(ctx, db, d, detail,
		model.FakeRequest{Table: "orphan", Count: 5, Seed: 1})
	if err == nil || !strings.Contains(err.Error(), "parent table authors is empty") {
		t.Fatalf("empty parent err = %v", err)
	}
	// Skipping the FK column avoids the empty-parent error.
	if _, err := Preview(ctx, db, d, detail, model.FakeRequest{
		Table: "orphan", Count: 5, Seed: 1,
		Columns: []model.FakeColumnPlan{{Column: "author_id", Generator: GenSkip}},
	}); err != nil {
		t.Fatalf("skip FK preview: %v", err)
	}

	// Enum with no values samples distinct existing values.
	if _, err := db.Exec(`CREATE TABLE tickets (
		id INTEGER PRIMARY KEY, state TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tickets (state) VALUES
		('open'), ('closed'), ('open')`); err != nil {
		t.Fatal(err)
	}
	svc.Invalidate()
	tickets := describe(t, svc, "tickets")
	preview, err := Preview(ctx, db, d, tickets, model.FakeRequest{
		Table: "tickets", Count: 20, Seed: 3,
		Columns: []model.FakeColumnPlan{{Column: "state", Generator: GenEnum}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range preview.Plans {
		if plan.Column == "state" &&
			!reflect.DeepEqual(plan.EnumValues, []string{"closed", "open"}) {
			t.Fatalf("sampled enum values = %v", plan.EnumValues)
		}
	}
	for _, row := range preview.Rows {
		if row[1] != "open" && row[1] != "closed" {
			t.Fatalf("enum preview value = %q", row[1])
		}
	}
}

func TestGenerateCancellationRollsBack(t *testing.T) {
	db, svc := openFakeDB(t)
	detail := describe(t, svc, "users")
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already cancelled before the first chunk
	_, err := Generate(ctx, db, drivers.SQLite{}, detail,
		model.FakeRequest{Table: "users", Count: 100, Seed: 1}, false, nil)
	if err == nil {
		t.Fatal("cancelled generate succeeded")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("users after cancel = %d err=%v", count, err)
	}
}

func TestChunkSizeParamLimit(t *testing.T) {
	if got := chunkSize(10, 100000); got != 500 {
		t.Fatalf("chunkSize(10) = %d", got)
	}
	if got := chunkSize(100, 100000); got != 300 {
		t.Fatalf("chunkSize(100) = %d, want 300 (30000 params)", got)
	}
	if got := chunkSize(0, 100); got != 1 {
		t.Fatalf("chunkSize(0) = %d", got)
	}
	if got := chunkSize(5, 3); got != 3 {
		t.Fatalf("chunkSize remaining = %d", got)
	}
}
