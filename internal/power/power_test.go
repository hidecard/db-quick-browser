package power

import (
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func cell(v string) model.Cell { return model.Cell{Kind: "text", Value: v} }

func TestDiffAndSync(t *testing.T) {
	cols := []string{"id", "name"}
	src := [][]model.Cell{{cell("1"), cell("Aung")}, {cell("2"), cell("May")}, {cell("3"), cell("Zaw")}}
	tgt := [][]model.Cell{{cell("1"), cell("Aung")}, {cell("2"), cell("May May")}, {cell("4"), cell("Hnin")}}
	diff := DiffRows(cols, []string{"id"}, src, tgt, 100)
	if diff.Added != 1 || diff.Removed != 1 || diff.Changed != 1 || diff.Unchanged != 1 {
		t.Fatalf("counts %+v", diff)
	}
	detail := model.TableDetail{Table: model.TableInfo{Name: "users"},
		Columns: []model.ColumnInfo{{Name: "id", Type: "INTEGER"}, {Name: "name", Type: "TEXT"}}}
	stmts, ins, upd, del, err := SyncStatements(drivers.SQLite{}, detail, diff)
	if err != nil || ins != 1 || upd != 1 || del != 1 || len(stmts) != 3 {
		t.Fatalf("sync %v %d %d %d %v", stmts, ins, upd, del, err)
	}
	joined := strings.Join(stmts, "\n")
	if !strings.Contains(joined, "INSERT INTO") || !strings.Contains(joined, "UPDATE") || !strings.Contains(joined, "DELETE FROM") {
		t.Fatalf("stmts %s", joined)
	}
}

func TestMigrationFormats(t *testing.T) {
	diff := model.SchemaDiff{
		TablesAdded: []string{"orders"},
		TablesChanged: []model.TableDiff{{Name: "users",
			ColumnsAdded: []model.ColumnInfo{{Name: "phone", Type: "TEXT"}}}},
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for format, want := range map[string]string{
		"sql": "Down", "laravel": "function down", "goose": "+goose Down", "golang-migrate": ".down.sql",
	} {
		res := GenerateMigration(diff, "CREATE TABLE orders (id INTEGER);", drivers.SQLite{}, format, "add orders!", now)
		all := ""
		for _, f := range res.Files {
			all += f.Filename + f.Content
		}
		if !strings.Contains(all, want) || !strings.Contains(all, "DROP TABLE") {
			t.Fatalf("%s: %s", format, all)
		}
	}
}

func TestMaskConsistency(t *testing.T) {
	a, _ := MaskValue("email", "real@x.com", 42)
	b, _ := MaskValue("email", "real@x.com", 42)
	c, _ := MaskValue("email", "other@x.com", 42)
	if a != b || a == c || !strings.HasSuffix(a, "@example.com") {
		t.Fatalf("%s %s %s", a, b, c)
	}
	phone, _ := MaskValue("phone", "09123", 1)
	if !strings.HasPrefix(phone, "09") || len(phone) != 11 {
		t.Fatalf("phone %s", phone)
	}
	if _, isNull := MaskValue("null", "x", 1); !isNull {
		t.Fatal("null rule")
	}
	if SuggestRule("customer_email") != "email" || SuggestRule("full_name") != "name" {
		t.Fatal("suggest")
	}
}

func TestNextRun(t *testing.T) {
	from := time.Date(2026, 12, 12, 10, 30, 0, 0, time.UTC) // Saturday
	daily := NextRun(model.ExportSchedule{Frequency: "daily", TimeOfDay: "02:00"}, from)
	if daily.Day() != 13 || daily.Hour() != 2 {
		t.Fatalf("daily %v", daily)
	}
	hourly := NextRun(model.ExportSchedule{Frequency: "hourly", TimeOfDay: "00:15"}, from)
	if hourly.Hour() != 11 || hourly.Minute() != 15 {
		t.Fatalf("hourly %v", hourly)
	}
	weekly := NextRun(model.ExportSchedule{Frequency: "weekly", TimeOfDay: "09:00", Weekday: 1}, from)
	if weekly.Weekday() != time.Monday {
		t.Fatalf("weekly %v", weekly)
	}
	name := ScheduleFilename("", model.ExportSchedule{Table: "Users", Format: "csv"}, from)
	if name != "users_2026-12-12_103000.csv" {
		t.Fatalf("filename %s", name)
	}
}

func TestAnalyticsAndERD(t *testing.T) {
	entries := []model.HistoryEntry{
		{SQL: "SELECT 1", DurationMs: 10, Success: true, CreatedAt: "2026-12-12T01:00:00Z", ProfileID: 1},
		{SQL: "SELECT  1", DurationMs: 30, Success: true, CreatedAt: "2026-12-12T02:00:00Z", ProfileID: 1},
		{SQL: "SELECT slow", DurationMs: 900, Success: false, CreatedAt: "2026-12-11T02:00:00Z", ProfileID: 2},
	}
	a := AnalyzeHistory(entries, nil)
	if a.TotalRuns != 3 || a.TotalErrors != 1 || a.MostRun[0].Runs != 2 || a.Slowest[0].MaxMs != 900 || len(a.PerDay) != 2 {
		t.Fatalf("%+v", a)
	}
	svg := ERDSVG(model.ERDData{Tables: []model.ERDTable{
		{Name: "users", Columns: []model.ColumnInfo{{Name: "id", Type: "INTEGER", PK: true}}},
		{Name: "orders", Columns: []model.ColumnInfo{{Name: "user_id", Type: "INTEGER"}},
			ForeignKeys: []model.FKInfo{{FromColumn: "user_id", ToTable: "users", ToColumn: "id"}}},
	}}, true)
	if !strings.Contains(svg.SVG, "<svg") || !strings.Contains(svg.SVG, "users") || svg.Width <= 0 {
		t.Fatalf("svg %+v", svg)
	}
}
