package advisor

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func TestSuggestFromExplain(t *testing.T) {
	detail := &model.TableDetail{
		Table: model.TableInfo{Name: "users", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", PK: true}, {Name: "city"}, {Name: "status"}, {Name: "created_at"},
		},
	}
	explain := model.ExplainResult{Root: &model.ExplainNode{
		Label: "Sort", Children: []*model.ExplainNode{
			{Label: "Seq Scan on users", NodeType: "Seq Scan", Table: "users",
				Warning: true, Rows: 250000, Detail: "filter: (city = 'Yangon')"},
		},
	}}
	sqlText := "SELECT * FROM users u WHERE u.city = 'Yangon' AND u.status = 'active' ORDER BY u.created_at DESC"
	suggestions := SuggestFromExplain(drivers.Postgres{}, sqlText, explain,
		map[string]*model.TableDetail{"users": detail})
	if len(suggestions) != 1 {
		t.Fatalf("suggestions = %+v", suggestions)
	}
	s := suggestions[0]
	if strings.Join(s.Columns, ",") != "city,status,created_at" {
		t.Fatalf("columns = %v", s.Columns)
	}
	if !strings.Contains(s.SQL, "CREATE INDEX") || !strings.Contains(s.Benefit, "High potential") {
		t.Fatalf("suggestion = %+v", s)
	}
	if strings.Contains(s.Benefit, "%") {
		t.Fatal("benefit invents a percentage")
	}
	// Existing index covering the columns -> no new index.
	detail.Indexes = []model.IndexInfo{{Name: "idx_users_city_status", Columns: []string{"city", "status", "created_at"}}}
	suggestions = SuggestFromExplain(drivers.Postgres{}, sqlText, explain,
		map[string]*model.TableDetail{"users": detail})
	if len(suggestions) != 1 || !suggestions[0].Existing {
		t.Fatalf("existing suggestion = %+v", suggestions)
	}
}

func TestAnalyzeTableSQLite(t *testing.T) {
	db, err := drivers.SQLite{}.Open(model.Profile{Path: filepath.Join(t.TempDir(), "a.db")}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE users (id INTEGER PRIMARY KEY);
		CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER REFERENCES users(id), status TEXT);
		CREATE INDEX idx_orders_status ON orders(status);
		CREATE INDEX idx_orders_status_user ON orders(status, user_id);
		CREATE INDEX idx_orders_status_dup ON orders(status);`); err != nil {
		t.Fatal(err)
	}
	svcDetail := model.TableDetail{
		Table: model.TableInfo{Name: "orders", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", PK: true}, {Name: "user_id"}, {Name: "status"},
		},
		Indexes: []model.IndexInfo{
			{Name: "idx_orders_status", Columns: []string{"status"}},
			{Name: "idx_orders_status_user", Columns: []string{"status", "user_id"}},
			{Name: "idx_orders_status_dup", Columns: []string{"status"}},
		},
		ForeignKeys: []model.FKInfo{{FromColumn: "user_id", ToTable: "users", ToColumn: "id"}},
	}
	analysis, err := AnalyzeTable(ctx, db, drivers.SQLite{}, svcDetail)
	if err != nil {
		t.Fatal(err)
	}
	duplicates := 0
	for _, ix := range analysis.Indexes {
		if ix.Duplicate {
			duplicates++
		}
		if ix.HasScans {
			t.Fatal("SQLite must not fabricate scan counts")
		}
	}
	if duplicates == 0 {
		t.Fatalf("no duplicate/redundant index detected: %+v", analysis.Indexes)
	}
	if len(analysis.Suggestions) != 1 || analysis.Suggestions[0].Columns[0] != "user_id" {
		t.Fatalf("FK suggestion = %+v", analysis.Suggestions)
	}
	if len(analysis.Notes) == 0 || !strings.Contains(analysis.Notes[0], "SQLite does not track") {
		t.Fatalf("notes = %v", analysis.Notes)
	}
}
