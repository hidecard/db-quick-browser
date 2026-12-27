package schema

import (
	"context"
	"database/sql"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

type fakeDialect struct {
	drivers.Dialect
	listCalls int
}

func (f *fakeDialect) ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error) {
	f.listCalls++
	return []model.TableInfo{{Name: "users", Type: "table"}}, nil
}

func (f *fakeDialect) ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error) {
	return []model.ColumnInfo{{Name: "id", Type: "INTEGER", PK: true}}, nil
}

func (f *fakeDialect) ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error) {
	return nil, nil
}

func (f *fakeDialect) ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error) {
	return nil, nil
}

func TestTablesCachedAndDescribeWhitelist(t *testing.T) {
	f := &fakeDialect{}
	s := New(f, nil)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		tables, err := s.Tables(ctx)
		if err != nil || len(tables) != 1 {
			t.Fatalf("Tables: %v %v", tables, err)
		}
	}
	if f.listCalls != 1 {
		t.Fatalf("expected 1 ListTables call (cached), got %d", f.listCalls)
	}
	detail, err := s.Describe(ctx, "users")
	if err != nil || len(detail.Columns) != 1 {
		t.Fatalf("Describe users: %+v %v", detail, err)
	}
	if _, err := s.Describe(ctx, "nope; DROP TABLE users"); err == nil {
		t.Fatal("Describe unknown table should error (whitelist)")
	}
}
