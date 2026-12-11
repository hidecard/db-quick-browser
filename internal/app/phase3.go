package app

import (
	"context"
	"sort"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/mutate"
	"dbquickbrowser/internal/query"
)

// Phase 3 bound methods: safe editing (preview/apply), the destructive
// statement guard, row detail, copy-as-INSERT, referenced-by and the
// audit log.

func (s *session) queryContext() (context.Context, context.CancelFunc) {
	timeout := time.Duration(s.profile.QueryTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return context.WithTimeout(context.Background(), timeout)
}

// PreviewChanges plans a ChangeSet without executing it. Allowed on
// read-only sessions (it only renders SQL); ApplyChanges is the gate.
func (a *App) PreviewChanges(sessionID string, cs model.ChangeSet) (model.ChangePreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ChangePreview{}, err
	}
	detail, err := s.schema.Describe(context.Background(), cs.Table)
	if err != nil {
		return model.ChangePreview{}, mapError(err)
	}
	preview, err := mutate.Preview(s.dialect, detail, cs)
	return preview, mapError(err)
}

// ApplyChanges executes a ChangeSet in one transaction and, on success
// only, writes one audit-log entry (kind update/insert/delete/mixed,
// masked SQL preview). Failures roll back inside mutate.Apply and are
// not audited — nothing changed, so there is nothing to record.
func (a *App) ApplyChanges(sessionID string, cs model.ChangeSet) (model.ApplyResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ApplyResult{}, err
	}
	detail, err := s.schema.Describe(context.Background(), cs.Table)
	if err != nil {
		return model.ApplyResult{}, mapError(err)
	}
	// Preview first: validates the batch and gives the masked statements
	// for the audit log. Read-only is still rejected inside Apply before
	// any SQL executes.
	preview, err := mutate.Preview(s.dialect, detail, cs)
	if err != nil {
		return model.ApplyResult{}, mapError(err)
	}
	ctx, cancel := s.queryContext()
	defer cancel()
	result, err := mutate.Apply(ctx, s.db, s.dialect, detail, cs, s.profile.ReadOnly)
	if err != nil {
		return model.ApplyResult{}, mapError(err)
	}
	a.clearStatsCache(sessionID)
	if store, err := a.requireStore(); err == nil {
		// The change is already committed; an audit-write failure must
		// not report the edit as failed.
		_ = store.AddAudit(model.AuditEntry{
			ProfileID:   s.profile.ID,
			ProfileName: s.profile.Name,
			Table:       cs.Table,
			Kind:        auditKind(preview),
			Affected:    result.Affected,
			SQLPreview:  auditSQLPreview(preview),
		})
	}
	return result, nil
}

func auditKind(preview model.ChangePreview) string {
	kind := ""
	for _, stmt := range preview.Statements {
		if kind == "" {
			kind = stmt.Kind
		} else if kind != stmt.Kind {
			return "mixed"
		}
	}
	return kind
}

// auditSQLPreview joins preview statements with their masked params, e.g.
// `UPDATE "users" SET "name" = ? WHERE "id" = ? -- params: [May, 1]`.
func auditSQLPreview(preview model.ChangePreview) string {
	parts := make([]string, len(preview.Statements))
	for i, stmt := range preview.Statements {
		parts[i] = stmt.SQL + " -- params: [" + strings.Join(stmt.Params, ", ") + "]"
	}
	return strings.Join(parts, ";\n")
}

// ClassifyQuery analyses one SQL-runner statement for the safety guard
// (WHERE-less UPDATE/DELETE, DROP/TRUNCATE/ALTER confirmation). It does
// not touch the database; the session only scopes it to a connection.
func (a *App) ClassifyQuery(sessionID, sqlText string) (model.ClassifyResult, error) {
	if _, err := a.getSession(sessionID); err != nil {
		return model.ClassifyResult{}, err
	}
	return drivers.AnalyzeStatement(sqlText), nil
}

// FetchRowDetail loads one full row by key for the detail drawer.
func (a *App) FetchRowDetail(sessionID, table string, key []model.KeyValue) (model.RowDetail, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.RowDetail{}, err
	}
	detail, err := s.schema.Describe(context.Background(), table)
	if err != nil {
		return model.RowDetail{}, mapError(err)
	}
	ctx, cancel := s.queryContext()
	defer cancel()
	row, err := query.FetchRowDetail(ctx, s.db, s.dialect, detail, key)
	return row, mapError(err)
}

// InsertSQLForRow renders a copyable INSERT for the given column values.
func (a *App) InsertSQLForRow(sessionID, table string, values []model.KeyValue) (string, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return "", err
	}
	detail, err := s.schema.Describe(context.Background(), table)
	if err != nil {
		return "", mapError(err)
	}
	sqlText, err := mutate.InsertSQL(s.dialect, detail, values)
	return sqlText, mapError(err)
}

// ReferencedBy counts, for each table with a foreign key to table, how
// many child rows reference the row identified by key. FKs whose
// referenced column is not part of the key (or is NULL) are skipped —
// they cannot be counted for this row. Identifiers come from
// introspection metadata and are still quoted; the value is bound.
func (a *App) ReferencedBy(sessionID, table string, key []model.KeyValue) ([]model.ReferencedBy, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	detail, err := s.schema.Describe(context.Background(), table)
	if err != nil {
		return nil, mapError(err)
	}
	ctx, cancel := s.queryContext()
	defer cancel()
	incoming, err := s.schema.IncomingFKs(ctx, table)
	if err != nil {
		return nil, mapError(err)
	}
	keyByColumn := map[string]model.CellValue{}
	for _, kv := range key {
		keyByColumn[kv.Column] = kv.Value
	}
	columnByName := map[string]model.ColumnInfo{}
	for _, c := range detail.Columns {
		columnByName[c.Name] = c
	}
	results := []model.ReferencedBy{}
	for _, fk := range incoming {
		value, ok := keyByColumn[fk.ToColumn]
		if !ok || value.IsNull {
			continue
		}
		var arg any = value.Value
		if col, ok := columnByName[fk.ToColumn]; ok {
			converted, err := mutate.ConvertValue(s.dialect, col, value)
			if err != nil {
				return nil, mapError(err)
			}
			arg = converted
		}
		sqlText := "SELECT COUNT(*) FROM " + s.dialect.QuoteIdent(fk.FromTable) +
			" WHERE " + s.dialect.QuoteIdent(fk.FromColumn) +
			" = " + s.dialect.Placeholder(1)
		var count int64
		if err := s.db.QueryRowContext(ctx, sqlText, arg).Scan(&count); err != nil {
			return nil, mapError(err)
		}
		results = append(results, model.ReferencedBy{
			FromTable: fk.FromTable, FromColumn: fk.FromColumn,
			ToColumn: fk.ToColumn, Count: count,
		})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].FromTable != results[j].FromTable {
			return results[i].FromTable < results[j].FromTable
		}
		return results[i].FromColumn < results[j].FromColumn
	})
	return results, nil
}

// ListAudit returns the newest applied-edit audit entries.
func (a *App) ListAudit(limit int) ([]model.AuditEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	entries, err := store.ListAudit(limit)
	return entries, mapError(err)
}
