// Package schema provides lazy schema introspection with a small cache:
// the table list loads on connect, column/index/FK metadata loads when a
// table is first opened, and DDL or a manual refresh invalidates it.
package schema

import (
	"context"
	"database/sql"
	"sync"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Service introspects one session's database.
type Service struct {
	dialect drivers.Dialect
	db      *sql.DB

	mu       sync.Mutex
	tables   []model.TableInfo
	details  map[string]model.TableDetail
	incoming map[string][]model.IncomingFK
}

func New(dialect drivers.Dialect, db *sql.DB) *Service {
	return &Service{dialect: dialect, db: db, details: map[string]model.TableDetail{}, incoming: map[string][]model.IncomingFK{}}
}

// Tables returns the cached table/view list, loading it on first call.
func (s *Service) Tables(ctx context.Context) ([]model.TableInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tables != nil {
		return s.tables, nil
	}
	tables, err := s.dialect.ListTables(ctx, s.db)
	if err != nil {
		return nil, err
	}
	s.tables = tables
	return tables, nil
}

// Describe returns full metadata for one table. The table name must exist
// in the introspected list — this is also the identifier whitelist the
// query builder relies on.
func (s *Service) Describe(ctx context.Context, table string) (model.TableDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if detail, ok := s.details[table]; ok {
		return detail, nil
	}
	if s.tables == nil {
		tables, err := s.dialect.ListTables(ctx, s.db)
		if err != nil {
			return model.TableDetail{}, err
		}
		s.tables = tables
	}
	var info *model.TableInfo
	for i := range s.tables {
		if s.tables[i].Name == table {
			info = &s.tables[i]
			break
		}
	}
	if info == nil {
		return model.TableDetail{}, model.NewError(
			"unknown_table", "Table not found: "+table, "", false)
	}
	cols, err := s.dialect.ListColumns(ctx, s.db, table)
	if err != nil {
		return model.TableDetail{}, err
	}
	indexes, err := s.dialect.ListIndexes(ctx, s.db, table)
	if err != nil {
		return model.TableDetail{}, err
	}
	fks, err := s.dialect.ListForeignKeys(ctx, s.db, table)
	if err != nil {
		return model.TableDetail{}, err
	}
	detail := model.TableDetail{
		Table: *info, Columns: cols, Indexes: indexes, ForeignKeys: fks,
	}
	detail.ComputeEditable()
	s.details[table] = detail
	return detail, nil
}

// Invalidate drops all cached metadata (after DDL or manual refresh).
func (s *Service) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tables = nil
	s.details = map[string]model.TableDetail{}
	s.incoming = map[string][]model.IncomingFK{}
}

// IncomingFKs returns foreign keys in other tables pointing at table
// ("referenced by"), cached until Invalidate. SQLite has no reverse-FK
// catalog query, so its dialect scans every table's FK list — caching
// keeps that off the per-row path.
func (s *Service) IncomingFKs(ctx context.Context, table string) ([]model.IncomingFK, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fks, ok := s.incoming[table]; ok {
		return fks, nil
	}
	fks, err := s.dialect.ListIncomingForeignKeys(ctx, s.db, table)
	if err != nil {
		return nil, err
	}
	if fks == nil {
		fks = []model.IncomingFK{}
	}
	s.incoming[table] = fks
	return fks, nil
}
