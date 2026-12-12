package app

import (
	"context"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/power"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/querybuilder"
)

// v0.8.0 bindings: query-result diff and visual query builder.
// Safety: the diff only ever runs single SELECT statements
// (forced read-only), and the builder only generates SQL text
// from structured input — it never executes anything.

// DiffQueryResults diffs two SELECT results (same or different
// sessions) by key column(s): added (source only), removed
// (target only), changed (same key, different values). Both
// statements must be a single SELECT — mutations are refused
// even on writable profiles, so the diff can never write.
func (a *App) DiffQueryResults(req model.QueryDiffRequest) (model.QueryDiffResult, error) {
	start := time.Now()
	src, err := a.getSession(req.SourceSession)
	if err != nil {
		return model.QueryDiffResult{}, err
	}
	tgt, err := a.getSession(req.TargetSession)
	if err != nil {
		return model.QueryDiffResult{}, err
	}
	limit := req.Limit
	if limit <= 0 || limit > 500000 {
		limit = 50000
	}
	srcRes, srcTrunc, err := a.runDiffSide(src, req.SourceSQL, "source", limit)
	if err != nil {
		return model.QueryDiffResult{}, err
	}
	tgtRes, tgtTrunc, err := a.runDiffSide(tgt, req.TargetSQL, "target", limit)
	if err != nil {
		return model.QueryDiffResult{}, err
	}
	res, err := power.DiffQueryResults(
		srcRes.Columns, tgtRes.Columns, req.KeyColumns,
		srcRes.Rows, tgtRes.Rows, 5000)
	if err != nil {
		return model.QueryDiffResult{}, mapError(err)
	}
	res.Truncated = srcTrunc || tgtTrunc
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// runDiffSide validates one side (single SELECT) and runs it
// forced read-only with the diff row cap (+1 to detect
// truncation).
func (a *App) runDiffSide(s *session, sqlText, side string, limit int) (model.QueryResult, bool, error) {
	statements := query.SplitSQLText(s.dialect.Name(), sqlText)
	if len(statements) != 1 {
		return model.QueryResult{}, false, model.NewError("invalid_diff",
			"The "+side+" diff query must be exactly one SELECT statement", "", false)
	}
	stmt := strings.TrimSpace(statements[0])
	if kind := s.dialect.Classify(stmt); kind != drivers.KindSelect {
		return model.QueryResult{}, false, model.NewError("read_only",
			"Query diff is read-only — the "+side+" query must be a SELECT (got "+string(kind)+")",
			"", false)
	}
	settings := a.settings()
	res, err := query.RunQueryCap(context.Background(), s.db, s.dialect,
		stmt, true, effectiveTimeout(s.profile, settings), limit+1)
	if err != nil {
		return model.QueryResult{}, false, mapError(err)
	}
	truncated := len(res.Rows) > limit || res.Truncated
	if len(res.Rows) > limit {
		res.Rows = res.Rows[:limit]
	}
	return res, truncated, nil
}

// BuildVisualQuery generates SELECT SQL from structured visual
// builder state for req.Dialect. It only generates text (runnable
// SQL + parameterized form); running it goes through the normal
// SQL runner with its read-only/confirm guards.
func (a *App) BuildVisualQuery(req model.QueryBuilderRequest) (model.QueryBuilderResult, error) {
	result, err := querybuilder.Build(req)
	if err != nil {
		return model.QueryBuilderResult{}, mapError(err)
	}
	return result, nil
}

// BuildVisualQueryForSession is BuildVisualQuery with the dialect
// taken from the live session, so generated SQL always matches
// the connection it will run on.
func (a *App) BuildVisualQueryForSession(sessionID string, req model.QueryBuilderRequest) (model.QueryBuilderResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.QueryBuilderResult{}, err
	}
	req.Dialect = s.dialect.Name()
	return a.BuildVisualQuery(req)
}
