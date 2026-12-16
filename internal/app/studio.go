package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/routing"
)

// Studio Phase 2/3 bound methods (docs/STUDIO_SPEC.md §4.2-§4.4):
// connection favourites, duplicate, pool status, explorer routines +
// object properties, bound-parameter execution and per-tab explicit
// transactions. The engine and safety model are extended, not
// rewritten: statements still go through query.RunQueryExec with the
// same classifier/read-only layers, on the pool or on the tab's
// transaction.

// --- Favourites & duplicate (Phase 2) ---

// SetProfileFavourite persists the favourite flag in app.db.
func (a *App) SetProfileFavourite(id int64, favourite bool) (model.Profile, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.Profile{}, err
	}
	profile, err := store.SetFavourite(id, favourite)
	if err != nil {
		return model.Profile{}, mapError(err)
	}
	profile.Password, profile.DraftToken = "", ""
	profile.SSHPassword, profile.SSHKeyPassphrase = "", ""
	profile.HasPassword = profile.SecretRef != ""
	profile.SSHHasPassword = profile.SSHSecretRef != ""
	profile.SSHHasKeyPassphrase = profile.SSHKeyPassphraseRef != ""
	return profile, nil
}

// DuplicateProfile clones a saved profile as "<name> copy" (numbered
// when taken). Secrets are copied inside the secrets store under fresh
// references — values never cross to the frontend or into app.db.
// Replica links, favourite flag and last-used/test state are not
// copied: the duplicate starts as a plain, untested profile.
func (a *App) DuplicateProfile(id int64) (model.Profile, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.Profile{}, err
	}
	source, err := store.GetProfile(id)
	if err != nil {
		return model.Profile{}, mapError(err)
	}
	existing, err := store.ListProfiles()
	if err != nil {
		return model.Profile{}, mapError(err)
	}
	taken := map[string]bool{}
	for _, p := range existing {
		taken[strings.ToLower(p.Name)] = true
	}
	name := source.Name + " copy"
	for n := 2; taken[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s copy %d", source.Name, n)
	}
	dup := source
	dup.ID = 0
	dup.Name = name
	dup.Favourite = false
	dup.LastUsedAt, dup.LastTestAt, dup.LastTestError = "", "", ""
	dup.LastTestOK = false
	dup.ReplicaProfileIDs = []int64{}
	dup.Password, dup.DraftToken, dup.SSHPassword, dup.SSHKeyPassphrase = "", "", "", ""
	dup.SSHClearKeyPassphrase = false

	// Copy each stored secret under a fresh reference.
	var copiedRefs []string
	copySecret := func(oldRef, suffix string) (string, error) {
		if oldRef == "" {
			return "", nil
		}
		if a.secrets == nil {
			return "", model.NewError("storage_unavailable",
				"Secret storage could not be opened", "", true)
		}
		value, err := a.secrets.Get(oldRef)
		if err != nil {
			return "", model.NewError("secret_store_failed",
				"Could not read the stored secret to duplicate it — re-enter the password on the copy instead",
				"", true)
		}
		ref, err := newSecretRef()
		if err != nil {
			return "", mapError(err)
		}
		ref += suffix
		if err := a.secrets.Set(ref, value); err != nil {
			return "", model.NewError("secret_store_failed",
				"Could not store the duplicated secret securely", "", true)
		}
		copiedRefs = append(copiedRefs, ref)
		return ref, nil
	}
	cleanup := func() {
		if a.secrets != nil {
			for _, ref := range copiedRefs {
				_ = a.secrets.Delete(ref)
			}
		}
	}
	if dup.SecretRef, err = copySecret(source.SecretRef, ""); err != nil {
		cleanup()
		return model.Profile{}, err
	}
	if dup.SSHSecretRef, err = copySecret(source.SSHSecretRef, ":ssh"); err != nil {
		cleanup()
		return model.Profile{}, err
	}
	if dup.SSHKeyPassphraseRef, err = copySecret(source.SSHKeyPassphraseRef, ":ssh-key-passphrase"); err != nil {
		cleanup()
		return model.Profile{}, err
	}
	saved, err := store.SaveProfile(dup)
	if err != nil {
		cleanup()
		return model.Profile{}, mapError(err)
	}
	saved.Password, saved.DraftToken, saved.SSHPassword, saved.SSHKeyPassphrase = "", "", "", ""
	saved.HasPassword = saved.SecretRef != ""
	saved.SSHHasPassword = saved.SSHSecretRef != ""
	saved.SSHHasKeyPassphrase = saved.SSHKeyPassphraseRef != ""
	return saved, nil
}

// recordTestOutcome stores the last test/connect outcome for a saved
// profile (dashboard failed count). Only the mapped, human message is
// stored — never a raw driver error that could embed credentials.
func (a *App) recordTestOutcome(profileID int64, runErr error) {
	if profileID == 0 {
		return
	}
	store, err := a.requireStore()
	if err != nil {
		return
	}
	if runErr == nil {
		_ = store.RecordTestResult(profileID, true, "")
		return
	}
	message := "Connection failed"
	if ae, ok := mapError(runErr).(*model.AppError); ok && ae.Message != "" {
		message = ae.Message
	}
	_ = store.RecordTestResult(profileID, false, message)
}

// --- Pool status, routines, object properties (Phase 2) ---

// GetPoolStatus reports the real database/sql pool snapshot for the
// live session. NoSQL browsers have no SQL pool; they never create a
// session here, so an unknown session is the honest n/a path in UI.
func (a *App) GetPoolStatus(sessionID string) (model.PoolStatus, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.PoolStatus{Supported: false, Note: "Not connected — pool status n/a."}, nil
	}
	stats := s.db.Stats()
	return model.PoolStatus{
		Supported: true, Driver: s.dialect.Name(),
		Open: stats.OpenConnections, InUse: stats.InUse, Idle: stats.Idle,
		WaitCount: stats.WaitCount, WaitDurationMs: stats.WaitDuration.Milliseconds(),
		MaxOpen: stats.MaxOpenConnections,
		Note:    "Live pool of this app to " + s.profile.Name + " (database/sql stats).",
	}, nil
}

// ListRoutines returns functions/procedures/triggers for the explorer
// tree, with the honest per-driver subset stated in the note.
func (a *App) ListRoutines(sessionID string) (model.RoutinesResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.RoutinesResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	result, err := drivers.ListRoutines(ctx, s.dialect, s.db, s.profile.Schema)
	if err != nil {
		// Introspection failure is reported, not hidden behind an
		// empty tree that looks checked.
		return model.RoutinesResult{
			Supported: false, Driver: s.dialect.Name(),
			Note:     "Routine introspection failed on this server — tables/views still work.",
			Routines: []model.RoutineInfo{},
		}, nil
	}
	if result.Routines == nil {
		result.Routines = []model.RoutineInfo{}
	}
	return result, nil
}

// GetObjectProperties is the inspector payload: full table detail
// (columns/PK/FK/indexes, whitelist-checked by Describe) plus size
// where the driver catalog exposes it (-1 = honest n/a).
func (a *App) GetObjectProperties(sessionID, table string) (model.ObjectProperties, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ObjectProperties{}, err
	}
	detail, err := s.schema.Describe(context.Background(), table)
	if err != nil {
		return model.ObjectProperties{}, mapError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	size, note := drivers.TableSizeBytes(ctx, s.dialect, s.db, s.profile.Schema, table)
	return model.ObjectProperties{Detail: detail, SizeBytes: size, SizeNote: note}, nil
}

// --- Bound parameters (Phase 3) ---

// DetectStatementParameters lists the :name / ? prompt parameters in
// SQL text (outside strings/comments). No session needed.
func (a *App) DetectStatementParameters(sqlText string) []model.QueryParameter {
	return query.DetectStatementParameters(sqlText)
}

// --- Per-tab transactions (Phase 3) ---

// tabTx is one explicit transaction pinned to a SQL Studio tab. The
// *sql.Tx holds one pooled connection until commit/rollback; closing
// the tab, disconnecting or reconnecting rolls it back (never a
// silent commit).
type tabTx struct {
	tx         *sql.Tx
	startedAt  time.Time
	statements int
}

// txNote is the driver DDL-transaction honesty matrix line shown in
// the UI next to the transaction controls.
func txNote(driver string) string {
	switch driver {
	case "postgres":
		return "PostgreSQL: DDL is transactional — rollback undoes schema changes too."
	case "sqlite":
		return "SQLite: DDL is transactional. A write transaction locks the database file for other connections."
	case "mysql":
		return "MySQL/MariaDB: DDL causes an implicit commit — rollback cannot undo DDL already run."
	case "sqlserver":
		return "SQL Server: most DDL is transactional, some statements implicitly commit — verify after rollback."
	case "oracle":
		return "Oracle: DDL causes an implicit commit — rollback cannot undo DDL already run."
	default:
		return "Transaction support depends on the driver."
	}
}

func (s *session) txState(sessionID, tabID string) model.TxState {
	state := model.TxState{
		SessionID: sessionID, TabID: tabID,
		ProfileID: s.profile.ID, ProfileName: s.profile.Name,
		Driver: s.dialect.Name(), ReadOnly: s.profile.ReadOnly,
		Note: txNote(s.dialect.Name()),
	}
	s.txMu.Lock()
	defer s.txMu.Unlock()
	if entry, ok := s.txs[tabID]; ok {
		state.Active = true
		state.StartedAt = entry.startedAt.UTC().Format(time.RFC3339)
		state.Statements = entry.statements
	}
	return state
}

// rollbackAllTx rolls back every open tab transaction. Called on
// disconnect/reconnect/shutdown — auto-rollback, never auto-commit.
func (s *session) rollbackAllTx() {
	s.txMu.Lock()
	txs := s.txs
	s.txs = map[string]*tabTx{}
	s.txMu.Unlock()
	for _, entry := range txs {
		_ = entry.tx.Rollback()
	}
}

func (a *App) auditTx(s *session, kind string, statements int) {
	store, err := a.requireStore()
	if err != nil {
		return
	}
	_ = store.AddAudit(model.AuditEntry{
		ProfileID: s.profile.ID, ProfileName: s.profile.Name,
		Table: "", Kind: kind, Affected: int64(statements),
		SQLPreview: kind + " (" + s.dialect.Name() + ")",
	})
}

// BeginTransaction starts an explicit transaction for one SQL Studio
// tab on its bound connection. Read-only connections cannot start a
// write transaction — refused here (backend layer), not just in UI.
func (a *App) BeginTransaction(sessionID, tabID string) (model.TxState, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.TxState{}, err
	}
	if tabID == "" {
		return model.TxState{}, model.NewError("invalid_tab",
			"A query tab is required to begin a transaction", "", false)
	}
	if s.profile.ReadOnly {
		return s.txState(sessionID, tabID), model.NewError("read_only",
			"This connection is read-only — write transactions cannot be started on it", "", false)
	}
	s.txMu.Lock()
	if s.txs == nil {
		s.txs = map[string]*tabTx{}
	}
	if _, active := s.txs[tabID]; active {
		s.txMu.Unlock()
		return s.txState(sessionID, tabID), model.NewError("tx_active",
			"This tab already has an open transaction — commit or roll back first", "", false)
	}
	s.txMu.Unlock()
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return s.txState(sessionID, tabID), mapError(err)
	}
	s.txMu.Lock()
	if _, active := s.txs[tabID]; active { // raced begin
		s.txMu.Unlock()
		_ = tx.Rollback()
		return s.txState(sessionID, tabID), model.NewError("tx_active",
			"This tab already has an open transaction — commit or roll back first", "", false)
	}
	s.txs[tabID] = &tabTx{tx: tx, startedAt: time.Now()}
	s.txMu.Unlock()
	a.auditTx(s, "tx-begin", 0)
	return s.txState(sessionID, tabID), nil
}

// finishTransaction commits or rolls back the tab's transaction.
func (a *App) finishTransaction(sessionID, tabID string, commit bool) (model.TxState, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.TxState{}, err
	}
	s.txMu.Lock()
	entry, active := s.txs[tabID]
	if active {
		delete(s.txs, tabID)
	}
	s.txMu.Unlock()
	if !active {
		return s.txState(sessionID, tabID), model.NewError("tx_none",
			"This tab has no open transaction", "", false)
	}
	var finishErr error
	kind := "tx-rollback"
	if commit {
		kind = "tx-commit"
		finishErr = entry.tx.Commit()
	} else {
		finishErr = entry.tx.Rollback()
	}
	a.auditTx(s, kind, entry.statements)
	if finishErr != nil {
		return s.txState(sessionID, tabID), mapError(finishErr)
	}
	return s.txState(sessionID, tabID), nil
}

// CommitTransaction commits the tab's explicit transaction.
func (a *App) CommitTransaction(sessionID, tabID string) (model.TxState, error) {
	return a.finishTransaction(sessionID, tabID, true)
}

// RollbackTransaction rolls back the tab's explicit transaction. Also
// called when a tab with an open transaction is closed.
func (a *App) RollbackTransaction(sessionID, tabID string) (model.TxState, error) {
	return a.finishTransaction(sessionID, tabID, false)
}

// GetTransactionState reports the tab's transaction state (visible
// state per tab; switching tabs never leaks another tab's state).
func (a *App) GetTransactionState(sessionID, tabID string) (model.TxState, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.TxState{}, err
	}
	return s.txState(sessionID, tabID), nil
}

// --- Tab runner with parameters / transaction / timeout override ---

// RunQueryTabParams is RunQueryTab with prompted bound parameters and
// a per-tab timeout override. Values bind as driver arguments (never
// interpolated); when the tab has an open transaction every statement
// runs inside it on the tab's bound connection (no replica routing).
// timeoutSec <= 0 uses the profile/settings default; an override is
// still capped by the profile timeout when one is set.
func (a *App) RunQueryTabParams(sessionID, tabID, sqlText string, params []model.ParamValue, timeoutSec int) ([]model.StatementResult, error) {
	return a.runQueryTab(sessionID, tabID, sqlText, params, timeoutSec)
}

func (a *App) runQueryTab(sessionID, tabID, sqlText string, params []model.ParamValue, timeoutSec int) ([]model.StatementResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if tabID == "" {
		tabID = fmt.Sprintf("tab-%d", a.counter.Add(1))
	}
	ctx, unregister := a.registerCancel(tabID)
	defer unregister()

	settings := a.settings()
	timeout := effectiveTimeout(s.profile, settings)
	if timeoutSec > 0 {
		timeout = time.Duration(timeoutSec) * time.Second
		if s.profile.QueryTimeoutSec > 0 &&
			timeout > time.Duration(s.profile.QueryTimeoutSec)*time.Second {
			timeout = time.Duration(s.profile.QueryTimeoutSec) * time.Second
		}
		if timeout > time.Hour {
			timeout = time.Hour
		}
	}

	// The tab's transaction, if any, pins execution to its connection.
	s.txMu.Lock()
	entry := s.txs[tabID]
	s.txMu.Unlock()

	spans := query.SplitStatements(s.dialect.Name(), sqlText)
	results := []model.StatementResult{}
	for i, span := range spans {
		boundSQL, args, bindErr := query.BindParameters(s.dialect, span.SQL, params)
		var result model.QueryResult
		var routedTo, note string
		var runErr error
		if bindErr != nil {
			runErr = bindErr
			result = model.QueryResult{Kind: string(s.dialect.Classify(span.SQL))}
		} else if entry != nil {
			routedTo = "transaction"
			result, runErr = query.RunQueryExec(ctx, entry.tx, nil, s.dialect,
				boundSQL, args, s.profile.ReadOnly, timeout, settings.ResultCap)
			s.txMu.Lock()
			entry.statements++
			s.txMu.Unlock()
		} else {
			result, routedTo, note, runErr = runRead(s, routing.OpQuery,
				s.dialect.Classify(span.SQL),
				func(db *sql.DB, d drivers.Dialect) (model.QueryResult, error) {
					return query.RunQueryExec(ctx, db, db, d, boundSQL, args,
						s.profile.ReadOnly, timeout, settings.ResultCap)
				})
		}
		result.RoutedTo, result.RoutingNote = routedTo, note
		if result.Columns == nil {
			result.Columns = []string{}
		}
		if result.Rows == nil {
			result.Rows = [][]model.Cell{}
		}
		// History records the SQL as written (:name placeholders,
		// never the prompted values).
		a.recordHistory(s, span.SQL, result, runErr)
		if runErr == nil && drivers.StmtKind(result.Kind).IsMutation() {
			// Audit log entry for SQL-runner mutations/DDL, with
			// placeholders only — bound values never enter the log.
			if store, serr := a.requireStore(); serr == nil {
				preview := strings.Join(strings.Fields(span.SQL), " ")
				if len(preview) > 300 {
					preview = preview[:300]
				}
				_ = store.AddAudit(model.AuditEntry{
					ProfileID: s.profile.ID, ProfileName: s.profile.Name,
					Table: drivers.AnalyzeStatement(span.SQL).TargetTable,
					Kind:  result.Kind, Affected: result.RowsAffected,
					SQLPreview: preview,
				})
			}
		}
		out := model.StatementResult{Index: i, SQL: span.SQL, Result: result}
		if runErr != nil {
			out.Error = mapError(runErr).Error()
			results = append(results, out)
			return results, nil
		}
		results = append(results, out)
		if result.Kind == string(drivers.KindDDL) {
			s.schema.Invalidate()
		}
		if drivers.StmtKind(result.Kind).IsMutation() {
			a.clearStatsCache(sessionID)
		}
	}
	return results, nil
}
