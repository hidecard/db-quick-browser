package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/crossdb"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/schema"
)

// Cross-database bindings (v0.10): SQLite ATTACH on a session +
// federated joins between profiles. All read-only: attached
// files open mode=ro, cross queries must be SELECT, federated
// sources must be tables or SELECTs. Writes never happen here.

// crossManager lazily opens the session's dedicated attach
// handle (SQLite sessions only).
func (a *App) crossManager(s *session) (*crossdb.Attachments, error) {
	if s.dialect.Name() != "sqlite" {
		return nil, model.NewError("unsupported_driver",
			"ATTACH is for SQLite sessions — connect a SQLite file first (federated join below works across any profiles)", "", false)
	}
	if s.cross == nil {
		manager, err := crossdb.Open(s.profile.Path, s.profile.ReadOnly)
		if err != nil {
			return nil, mapError(err)
		}
		s.cross = manager
	}
	return s.cross, nil
}

func (a *App) CrossAttach(sessionID, path, alias string) ([]model.AttachedDB, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	manager, err := a.crossManager(s)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	list, err := manager.Attach(ctx, path, alias)
	return list, mapError(err)
}

func (a *App) CrossDetach(sessionID, alias string) ([]model.AttachedDB, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	manager, err := a.crossManager(s)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	list, err := manager.Detach(ctx, alias)
	return list, mapError(err)
}

func (a *App) CrossListAttached(sessionID string) ([]model.AttachedDB, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if s.cross == nil {
		return []model.AttachedDB{}, nil
	}
	return s.cross.List(), nil
}

// CrossListTables lists one schema: "" / "main" for the session
// file, otherwise an attached alias.
func (a *App) CrossListTables(sessionID, alias string) ([]model.TableInfo, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	manager, err := a.crossManager(s)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tables, err := manager.Tables(ctx, alias)
	return tables, mapError(err)
}

// CrossRunQuery runs one SELECT across main + attached schemas,
// e.g. SELECT * FROM aux.users JOIN main.orders ON ...
func (a *App) CrossRunQuery(sessionID, sqlText string) (model.QueryResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.QueryResult{}, err
	}
	manager, err := a.crossManager(s)
	if err != nil {
		return model.QueryResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(),
		effectiveTimeout(s.profile, a.settings()))
	defer cancel()
	result, err := manager.RunQuery(ctx, sqlText, a.settings().ResultCap)
	a.recordHistory(s, sqlText, result, err)
	return result, mapError(err)
}

// FederatedJoin fetches both sides (table or SELECT per profile)
// and hash-joins in memory. Progress is emitted on
// "crossdb:progress"; CancelJob(req.JobID) aborts between sides.
func (a *App) FederatedJoin(req model.FederatedJoinRequest) (model.FederatedJoinResult, error) {
	start := time.Now()
	cap := crossdb.NormalizeCap(req.Cap)
	if req.JobID == "" {
		req.JobID = fmt.Sprintf("crossdb-%d", a.counter.Add(1))
	}
	ctx, unregister := a.registerCancel(req.JobID)
	defer unregister()
	progress := a.newProgressEmitter("crossdb:progress", req.JobID)

	leftCols, leftRows, err := a.fetchFederatedSide(ctx, req.Left, cap, "left")
	if err != nil {
		progress.emit(0, 0, false, mapError(err).Error())
		return model.FederatedJoinResult{}, mapError(err)
	}
	progress.emit(int64(len(leftRows)), 0, false, "")
	rightCols, rightRows, err := a.fetchFederatedSide(ctx, req.Right, cap, "right")
	if err != nil {
		progress.emit(int64(len(leftRows)), 0, false, mapError(err).Error())
		return model.FederatedJoinResult{}, mapError(err)
	}
	progress.emit(int64(len(leftRows)+len(rightRows)), 0, false, "")
	result, err := crossdb.Join(leftCols, leftRows, rightCols, rightRows,
		req.LeftKey, req.RightKey, req.JoinType, cap)
	if err != nil {
		progress.emit(0, 0, false, mapError(err).Error())
		return model.FederatedJoinResult{}, mapError(err)
	}
	result.DurationMs = time.Since(start).Milliseconds()
	progress.emit(int64(len(result.Rows)), 0, true, "")
	return result, nil
}

// CrossExportJoin re-runs the join and renders CSV/JSON text for
// SaveTextFile.
func (a *App) CrossExportJoin(req model.FederatedJoinRequest, format string) (string, error) {
	result, err := a.FederatedJoin(req)
	if err != nil {
		return "", err
	}
	text, err := crossdb.RenderExport(result, format)
	return text, mapError(err)
}

// fetchFederatedSide opens the profile (primary connection;
// read-only layers applied when the profile is read-only),
// fetches at most cap rows, and errors honestly past the cap.
func (a *App) fetchFederatedSide(ctx context.Context,
	source model.FederatedSource, cap int, side string) (
	[]string, [][]model.Cell, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, nil, err
	}
	profile, err := store.GetProfile(source.ProfileID)
	if err != nil {
		return nil, nil, mapError(err)
	}
	dialect, err := dialectFor(profile)
	if err != nil {
		return nil, nil, err
	}
	db, tunnel, err := a.openProfile(profile, dialect,
		a.storedSecret(profile), a.storedSSHSecret(profile),
		a.storedSSHKeyPassphrase(profile))
	if err != nil {
		return nil, nil, mapError(err)
	}
	defer db.Close()
	if tunnel != nil {
		defer tunnel.Close()
	}
	timeout := effectiveTimeout(profile, a.settings())
	sideCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := db.PingContext(sideCtx); err != nil {
		return nil, nil, mapError(err)
	}
	if profile.ReadOnly {
		if err := dialect.ApplyReadOnly(sideCtx, db); err != nil {
			return nil, nil, mapError(err)
		}
	}
	sqlText := strings.TrimSpace(source.SQL)
	if sqlText == "" {
		table := strings.TrimSpace(source.Table)
		if table == "" {
			return nil, nil, model.NewError("invalid_join",
				"The "+side+" side needs a table or a SELECT", "", false)
		}
		detail, err := schema.New(dialect, db).Describe(sideCtx, table)
		if err != nil {
			return nil, nil, mapError(err)
		}
		cols := make([]string, len(detail.Columns))
		for i, c := range detail.Columns {
			cols[i] = dialect.QuoteIdent(c.Name)
		}
		sqlText = "SELECT " + strings.Join(cols, ", ") + " FROM " +
			dialect.QuoteIdent(detail.Table.Name) +
			drivers.LimitSuffix(dialect, cap+1, false)
	} else {
		spans := query.SplitStatements(dialect.Name(), sqlText)
		if len(spans) != 1 {
			return nil, nil, model.NewError("invalid_join",
				"The "+side+" side needs exactly one SELECT", "", false)
		}
		sqlText = spans[0].SQL
		if dialect.Classify(sqlText) != drivers.KindSelect {
			return nil, nil, model.NewError("invalid_join",
				"The "+side+" side must be a SELECT (read-only)", "", false)
		}
	}
	result, err := query.RunQueryCap(sideCtx, db, dialect, sqlText,
		true, timeout, cap)
	if err != nil {
		return nil, nil, err
	}
	if result.Truncated {
		return nil, nil, model.NewError("join_cap_exceeded",
			fmt.Sprintf("The %s side has more than %d rows — add a WHERE clause to narrow it, or raise the cap (max %d). Joining a partial side would silently drop matches.",
				side, cap, crossdb.MaxCap), "", false)
	}
	if result.Rows == nil {
		result.Rows = [][]model.Cell{}
	}
	return result.Columns, result.Rows, nil
}
