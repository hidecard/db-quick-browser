// Package app exposes the Wails bound methods. It owns the session
// registry (sessionID -> live DB + profile + schema cache) and maps every
// failure into the model.AppError shape before it reaches the frontend.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/schema"
	"dbquickbrowser/internal/storage"
)

type session struct {
	info    model.SessionInfo
	profile model.Profile
	db      *sql.DB
	dialect drivers.Dialect
	schema  *schema.Service
}

// App is the Wails-bound application object.
type App struct {
	ctx   context.Context
	store *storage.Store

	mu       sync.Mutex
	sessions map[string]*session
	counter  atomic.Int64
}

// New creates the app and opens app.db in the OS config directory.
// A storage failure is deferred: bound methods report it as an AppError
// instead of crashing before the window opens.
func New() *App {
	a := &App{sessions: map[string]*session{}}
	if path, err := storage.DefaultPath(); err == nil {
		if store, err := storage.Open(path); err == nil {
			a.store = store
		}
	}
	return a
}

// NewWithStore is for tests.
func NewWithStore(store *storage.Store) *App {
	return &App{store: store, sessions: map[string]*session{}}
}

// Startup is called by Wails when the window is ready.
func (a *App) Startup(ctx context.Context) { a.ctx = ctx }

// Shutdown closes sessions and storage.
func (a *App) Shutdown(context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, s := range a.sessions {
		s.db.Close()
		delete(a.sessions, id)
	}
	if a.store != nil {
		a.store.Close()
	}
}

func (a *App) requireStore() (*storage.Store, error) {
	if a.store == nil {
		return nil, model.NewError("storage_unavailable",
			"App storage could not be opened", "", true)
	}
	return a.store, nil
}

func (a *App) getSession(sessionID string) (*session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[sessionID]
	if !ok {
		return nil, model.NewError("session_not_found",
			"Session is not connected — reconnect the profile", "", true)
	}
	return s, nil
}

func dialectFor(driver string) (drivers.Dialect, error) {
	switch driver {
	case "", "sqlite":
		return drivers.SQLite{}, nil
	default:
		return nil, model.NewError("unsupported_driver",
			"Driver not supported yet: "+driver+" (MySQL/PostgreSQL arrive in Phase 2)", "", false)
	}
}

// mapError converts arbitrary errors into the AppError shape with a
// human-readable message.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if ae, ok := err.(*model.AppError); ok {
		return ae
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "no such file"), strings.Contains(msg, "unable to open database file"):
		return model.NewError("db_not_found",
			"Database file not found — check the path", msg, true)
	case strings.Contains(msg, "database is locked"):
		return model.NewError("db_locked",
			"Database is locked by another app — close it and retry", msg, true)
	case strings.Contains(msg, "readonly"), strings.Contains(msg, "read-only"):
		return model.NewError("read_only",
			"Database refused the write (read-only connection)", msg, false)
	case strings.Contains(msg, "file is not a database"), strings.Contains(msg, "file is encrypted"):
		return model.NewError("not_a_database",
			"This file is not a SQLite database", msg, false)
	default:
		return model.NewError("internal", "Something went wrong", msg, false)
	}
}

// --- Profiles ---

func (a *App) ListProfiles() ([]model.Profile, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	profiles, err := store.ListProfiles()
	return profiles, mapError(err)
}

func (a *App) SaveProfile(p model.Profile) (model.Profile, error) {
	store, err := a.requireStore()
	if err != nil {
		return p, err
	}
	if _, err := dialectFor(p.Driver); err != nil {
		return p, err
	}
	saved, err := store.SaveProfile(p)
	return saved, mapError(err)
}

func (a *App) DeleteProfile(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteProfile(id))
}

// TestConnection opens a throwaway connection, pings it, and reports the
// server version and read-only state.
func (a *App) TestConnection(p model.Profile) (model.TestResult, error) {
	dialect, err := dialectFor(p.Driver)
	if err != nil {
		return model.TestResult{}, err
	}
	start := time.Now()
	db, err := dialect.Open(p, "")
	if err != nil {
		return model.TestResult{}, mapError(err)
	}
	defer db.Close()
	timeout := time.Duration(p.ConnectTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return model.TestResult{}, mapError(err)
	}
	version, err := dialect.ServerVersion(ctx, db)
	if err != nil {
		return model.TestResult{}, mapError(err)
	}
	return model.TestResult{
		OK: true, ServerVersion: version, Database: p.Path,
		ReadOnly: p.ReadOnly, DurationMs: time.Since(start).Milliseconds(),
		Message: fmt.Sprintf("%s %s · %d ms", dialect.Name(), version, time.Since(start).Milliseconds()),
	}, nil
}

// --- Sessions ---

func (a *App) ConnectProfile(profileID int64) (model.SessionInfo, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.SessionInfo{}, err
	}
	profile, err := store.GetProfile(profileID)
	if err != nil {
		return model.SessionInfo{}, mapError(err)
	}
	dialect, err := dialectFor(profile.Driver)
	if err != nil {
		return model.SessionInfo{}, err
	}
	db, err := dialect.Open(profile, "")
	if err != nil {
		return model.SessionInfo{}, mapError(err)
	}
	timeout := time.Duration(profile.ConnectTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return model.SessionInfo{}, mapError(err)
	}
	if profile.ReadOnly {
		// Layer 3 (session level) on top of the mode=ro file open.
		if err := dialect.ApplyReadOnly(ctx, db); err != nil {
			db.Close()
			return model.SessionInfo{}, mapError(err)
		}
	}
	version, _ := dialect.ServerVersion(ctx, db)
	id := fmt.Sprintf("session-%d", a.counter.Add(1))
	info := model.SessionInfo{
		ID: id, ProfileID: profile.ID, ProfileName: profile.Name,
		Driver: dialect.Name(), ReadOnly: profile.ReadOnly, ServerVersion: version,
	}
	a.mu.Lock()
	a.sessions[id] = &session{
		info: info, profile: profile, db: db, dialect: dialect,
		schema: schema.New(dialect, db),
	}
	a.mu.Unlock()
	return info, nil
}

func (a *App) Disconnect(sessionID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[sessionID]
	if !ok {
		return nil
	}
	delete(a.sessions, sessionID)
	return s.db.Close()
}

// --- Schema & data ---

func (a *App) ListTables(sessionID string) ([]model.TableInfo, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	tables, err := s.schema.Tables(context.Background())
	return tables, mapError(err)
}

func (a *App) DescribeTable(sessionID, table string) (model.TableDetail, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.TableDetail{}, err
	}
	detail, err := s.schema.Describe(context.Background(), table)
	return detail, mapError(err)
}

func (a *App) FetchPage(sessionID string, req model.PageRequest) (model.Page, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.Page{}, err
	}
	detail, err := s.schema.Describe(context.Background(), req.Table)
	if err != nil {
		return model.Page{}, mapError(err)
	}
	timeout := time.Duration(s.profile.QueryTimeoutSec) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	page, err := query.FetchPage(ctx, s.db, s.dialect, detail, req)
	return page, mapError(err)
}

// RunQuery executes one statement and records it in history either way.
func (a *App) RunQuery(sessionID, sqlText string) (model.QueryResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.QueryResult{}, err
	}
	timeout := time.Duration(s.profile.QueryTimeoutSec) * time.Second
	result, runErr := query.RunQuery(
		context.Background(), s.db, s.dialect, sqlText, s.profile.ReadOnly, timeout)

	if store, err := a.requireStore(); err == nil {
		entry := model.HistoryEntry{
			ProfileID: s.profile.ID, SQL: sqlText, Kind: result.Kind,
			DurationMs: result.DurationMs, RowsReturned: result.RowsReturned,
			RowsAffected: result.RowsAffected, Success: runErr == nil,
		}
		if entry.Kind == "" {
			entry.Kind = string(s.dialect.Classify(sqlText))
		}
		if runErr != nil {
			entry.Error = runErr.Error()
		}
		_ = store.AddHistory(entry)
	}
	// DDL may have changed the schema; drop the cache.
	if result.Kind == string(drivers.KindDDL) && runErr == nil {
		s.schema.Invalidate()
	}
	return result, mapError(runErr)
}

func (a *App) ListHistory(limit int) ([]model.HistoryEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	entries, err := store.ListHistory(limit)
	return entries, mapError(err)
}
