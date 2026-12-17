// Package app exposes the Wails bound methods. It owns the session
// registry (sessionID -> live DB + profile + schema cache) and maps every
// failure into the model.AppError shape before it reaches the frontend.
package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dbquickbrowser/internal/crossdb"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/pipeline"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/recovery"
	"dbquickbrowser/internal/routing"
	"dbquickbrowser/internal/schema"
	"dbquickbrowser/internal/secrets"
	"dbquickbrowser/internal/sshtunnel"
	"dbquickbrowser/internal/storage"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type session struct {
	info    model.SessionInfo
	profile model.Profile
	db      *sql.DB
	dialect drivers.Dialect
	schema  *schema.Service
	tunnel  *sshtunnel.Tunnel    // nil unless the profile uses SSH
	replica *replicaConn         // nil unless a read replica is connected
	cross   *crossdb.Attachments // lazy SQLite ATTACH handle
	// Studio Phase 3: explicit per-tab transactions on this session.
	txMu sync.Mutex
	txs  map[string]*tabTx
}

// draftEntry is a password parsed from a connection URL, held in memory
// only until the profile is saved (or the token expires). It never
// crosses back to the frontend.
type draftEntry struct {
	password string
	expires  time.Time
}

// App is the Wails-bound application object.
type App struct {
	ctx     context.Context
	store   *storage.Store
	secrets *secrets.Store

	mu       sync.Mutex
	sessions map[string]*session
	drafts   map[string]draftEntry
	counter  atomic.Int64

	// Phase 4: cancellation registry shared by query tabs (CancelQuery)
	// and export/backup jobs (CancelJob), plus the column-stats cache.
	// Both maps are lazily initialised so a zero-value App still works.
	jobsMu     sync.Mutex
	cancels    map[string]cancelEntry
	statsMu    sync.Mutex
	statsCache map[string]model.ColumnStats

	// Monitoring size snapshots: last scheduled attempt per
	// profile (so a failing size query is not retried every tick).
	snapMu       sync.Mutex
	snapAttempts map[int64]time.Time

	// Studio Phase 9: pause/cancel controls for running pipelines,
	// keyed by job id. Pause takes effect between batches.
	pipeMu       sync.Mutex
	pipeControls map[string]*pipeline.Control
}

// New creates the app and opens app.db in the OS config directory.
// A storage failure is deferred: bound methods report it as an AppError
// instead of crashing before the window opens.
func New() *App {
	a := &App{sessions: map[string]*session{}, drafts: map[string]draftEntry{}}
	if path, err := storage.DefaultPath(); err == nil {
		if store, err := storage.Open(path); err == nil {
			a.store = store
			a.secrets = secrets.New(filepath.Dir(path))
		}
	}
	return a
}

// NewWithStore is for tests. The secret store uses the app.db directory
// for its encrypted fallback, same as production.
func NewWithStore(store *storage.Store) *App {
	a := &App{store: store, sessions: map[string]*session{}, drafts: map[string]draftEntry{}}
	if store != nil {
		a.secrets = secrets.New(filepath.Dir(store.Path()))
	}
	return a
}

// Startup is called by Wails when the window is ready.
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	// Drag & drop: hand dropped file paths to the frontend, which
	// decides (SQLite file -> open/create profile).
	a.startScheduler()
	// Professional scheduled audit export: app-open due check
	// (no-op unless entitled + enabled + due).
	go func() { _, _ = a.RunDueAuditExport() }()
	runtime.OnFileDrop(ctx, func(x, y int, paths []string) {
		runtime.EventsEmit(ctx, "file-drop", paths)
	})
}

// Shutdown closes sessions and storage.
func (a *App) Shutdown(context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, s := range a.sessions {
		s.close()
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

// dialectFor is the app's name for drivers.For, the shared
// profile->dialect mapping (also used by the dbqb CLI).
func dialectFor(p model.Profile) (drivers.Dialect, error) {
	return drivers.For(p)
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
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "access denied"),
		strings.Contains(lower, "password authentication failed"),
		strings.Contains(lower, "authentication failed"),
		strings.Contains(lower, "authenticationfailed"),
		strings.Contains(lower, "login failed for user"),
		strings.Contains(lower, "ora-01017"),
		strings.Contains(lower, "wrongpass"),
		strings.Contains(lower, "noauth"),
		strings.Contains(lower, "no password supplied"):
		return model.NewError("auth_failed",
			"Login failed — check the username and password", msg, false)
	case strings.Contains(lower, "i/o timeout"),
		strings.Contains(lower, "deadline exceeded"),
		strings.Contains(lower, "timeout expired"),
		strings.Contains(lower, "context deadline"):
		return model.NewError("connect_timeout",
			"Connection timed out — check the host, port and network/VPN", msg, true)
	case strings.Contains(lower, "connection refused"),
		strings.Contains(lower, "no such host"),
		strings.Contains(lower, "dial tcp"):
		return model.NewError("connect_failed",
			"Could not connect — check the host and port, and that the server is running", msg, true)
	case recovery.IsConnectionLost(err):
		return model.NewError("connection_lost",
			"Connection lost — the server may have restarted or the network dropped. Reconnect to continue; writes are never retried automatically, so verify any write that was in flight.", msg, true)
	case strings.Contains(lower, "ora-12514"),
		strings.Contains(lower, "ora-12505"):
		return model.NewError("unknown_database",
			"Oracle listener does not know that service name/SID — check the service name (Database field)", msg, false)
	case strings.Contains(lower, "unknown database"),
		strings.Contains(lower, "cannot open database"),
		strings.Contains(lower, "does not exist") && strings.Contains(lower, "database"):
		return model.NewError("unknown_database",
			"That database does not exist on the server — check the database name", msg, false)
	case strings.Contains(lower, "x509"),
		strings.Contains(lower, "tls:"),
		strings.Contains(lower, "certificate"),
		strings.Contains(lower, "ssl is not enabled"),
		strings.Contains(lower, "server does not support ssl"):
		return model.NewError("tls_failed",
			"TLS connection failed — check the TLS mode and CA file", msg, false)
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
	if err != nil {
		return nil, mapError(err)
	}
	for i := range profiles {
		profiles[i].Password, profiles[i].DraftToken = "", ""
		profiles[i].SSHPassword, profiles[i].SSHKeyPassphrase = "", ""
		profiles[i].SSHClearKeyPassphrase = false
		profiles[i].HasPassword = profiles[i].SecretRef != ""
		profiles[i].SSHHasPassword = profiles[i].SSHSecretRef != ""
		profiles[i].SSHHasKeyPassphrase = profiles[i].SSHKeyPassphraseRef != ""
	}
	return profiles, nil
}

// resolveDraftPassword peeks (consume=false) or consumes a draft token.
func (a *App) resolveDraftPassword(token string, consume bool) (string, bool) {
	if token == "" {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.drafts == nil {
		a.drafts = map[string]draftEntry{}
	}
	entry, ok := a.drafts[token]
	if !ok {
		return "", false
	}
	if time.Now().After(entry.expires) {
		delete(a.drafts, token)
		return "", false
	}
	if consume {
		delete(a.drafts, token)
	}
	return entry.password, true
}

// storedSecret returns the saved password for a profile, "" if none.
func (a *App) storedSecret(p model.Profile) string {
	if a.secrets == nil || p.SecretRef == "" {
		return ""
	}
	pw, err := a.secrets.Get(p.SecretRef)
	if err != nil {
		return ""
	}
	return pw
}

// passwordFor resolves the password to connect with, in order: explicit
// transient password, draft token (peeked), stored secret (by ref, or by
// looking up the saved profile when ID is set).
func (a *App) passwordFor(p model.Profile) string {
	if p.Password != "" {
		return p.Password
	}
	if pw, ok := a.resolveDraftPassword(p.DraftToken, false); ok {
		return pw
	}
	if pw := a.storedSecret(p); pw != "" {
		return pw
	}
	if p.ID != 0 {
		if store, err := a.requireStore(); err == nil {
			if saved, err := store.GetProfile(p.ID); err == nil {
				return a.storedSecret(saved)
			}
		}
	}
	return ""
}

func (a *App) SaveProfile(p model.Profile) (model.Profile, error) {
	store, err := a.requireStore()
	if err != nil {
		return p, err
	}
	validated, err := validateProfile(p)
	if err != nil {
		return p, err
	}
	p = validated
	// Password input: explicit field wins, else consume the draft token.
	password := p.Password
	if password == "" && p.DraftToken != "" {
		if pw, ok := a.resolveDraftPassword(p.DraftToken, true); ok {
			password = pw
		}
	}
	// Preserve the existing secret refs on update when the form did
	// not send them back (the SSH refs are never sent to the frontend).
	if p.ID != 0 && (p.SecretRef == "" || p.SSHSecretRef == "" || p.SSHKeyPassphraseRef == "") {
		if saved, err := store.GetProfile(p.ID); err == nil {
			if p.SecretRef == "" {
				p.SecretRef = saved.SecretRef
			}
			if p.SSHSecretRef == "" {
				p.SSHSecretRef = saved.SSHSecretRef
			}
			if p.SSHKeyPassphraseRef == "" {
				p.SSHKeyPassphraseRef = saved.SSHKeyPassphraseRef
			}
		}
	}
	// Validate SSH before storing anything, seeing the stored SSH
	// password as satisfying the key-or-password rule.
	sshPassword := p.SSHPassword
	if sshPassword == "" {
		sshPassword = a.storedSSHSecret(p)
	}
	keyPassphrase := p.SSHKeyPassphrase
	if keyPassphrase == "" && !p.SSHClearKeyPassphrase {
		keyPassphrase = a.storedSSHKeyPassphrase(p)
	}
	if err := validateSSHProfile(p, sshPassword, keyPassphrase); err != nil {
		return p, err
	}
	if password != "" {
		if a.secrets == nil {
			return p, model.NewError("storage_unavailable",
				"Secret storage could not be opened", "", true)
		}
		if p.SecretRef == "" {
			ref, err := newSecretRef()
			if err != nil {
				return p, mapError(err)
			}
			p.SecretRef = ref
		}
		if err := a.secrets.Set(p.SecretRef, password); err != nil {
			return p, model.NewError("secret_store_failed",
				"Could not store the password securely", err.Error(), true)
		}
	}
	if p.SSHPassword != "" {
		if a.secrets == nil {
			return p, model.NewError("storage_unavailable",
				"Secret storage could not be opened", "", true)
		}
		if p.SSHSecretRef == "" {
			ref, err := newSecretRef()
			if err != nil {
				return p, mapError(err)
			}
			p.SSHSecretRef = ref + ":ssh"
		}
		if err := a.secrets.Set(p.SSHSecretRef, p.SSHPassword); err != nil {
			return p, model.NewError("secret_store_failed",
				"Could not store the SSH password securely", err.Error(), true)
		}
	}
	// Key passphrase: a new value is stored in the secrets store
	// (never app.db); SSHClearKeyPassphrase with no new value
	// deletes the stored one. A new value wins over clear.
	if p.SSHKeyPassphrase != "" {
		if a.secrets == nil {
			return p, model.NewError("storage_unavailable",
				"Secret storage could not be opened", "", true)
		}
		if p.SSHKeyPassphraseRef == "" {
			ref, err := newSecretRef()
			if err != nil {
				return p, mapError(err)
			}
			p.SSHKeyPassphraseRef = ref + ":ssh-key-passphrase"
		}
		if err := a.secrets.Set(p.SSHKeyPassphraseRef, p.SSHKeyPassphrase); err != nil {
			return p, model.NewError("secret_store_failed",
				"Could not store the SSH key passphrase securely", err.Error(), true)
		}
	} else if p.SSHClearKeyPassphrase {
		if p.SSHKeyPassphraseRef != "" && a.secrets != nil {
			_ = a.secrets.Delete(p.SSHKeyPassphraseRef)
		}
		p.SSHKeyPassphraseRef = ""
	}
	p.Password, p.DraftToken, p.SSHPassword, p.SSHKeyPassphrase = "", "", "", ""
	p.SSHClearKeyPassphrase = false
	saved, err := store.SaveProfile(p)
	if err != nil {
		return saved, mapError(err)
	}
	saved.Password, saved.DraftToken, saved.SSHPassword, saved.SSHKeyPassphrase = "", "", "", ""
	saved.SSHClearKeyPassphrase = false
	saved.HasPassword = saved.SecretRef != ""
	saved.SSHHasPassword = saved.SSHSecretRef != ""
	saved.SSHHasKeyPassphrase = saved.SSHKeyPassphraseRef != ""
	return saved, nil
}

func newSecretRef() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "profile-" + hex.EncodeToString(buf), nil
}

func (a *App) DeleteProfile(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	profile, getErr := store.GetProfile(id)
	if err := store.DeleteProfile(id); err != nil {
		return mapError(err)
	}
	if getErr == nil && a.secrets != nil {
		if profile.SecretRef != "" {
			_ = a.secrets.Delete(profile.SecretRef)
		}
		if profile.SSHSecretRef != "" {
			_ = a.secrets.Delete(profile.SSHSecretRef)
		}
		if profile.SSHKeyPassphraseRef != "" {
			_ = a.secrets.Delete(profile.SSHKeyPassphraseRef)
		}
	}
	return nil
}

// TestConnection opens a throwaway connection, pings it, and reports the
// server version and read-only state. For a saved profile the outcome
// is recorded (Studio Phase 2 failed-test tracking).
func (a *App) TestConnection(p model.Profile) (model.TestResult, error) {
	result, err := a.testConnection(p)
	a.recordTestOutcome(p.ID, err)
	return result, err
}

func (a *App) testConnection(p model.Profile) (model.TestResult, error) {
	if isNoSQLDriver(p.Driver) {
		return a.testNoSQLConnection(p)
	}
	dialect, err := dialectFor(p)
	if err != nil {
		return model.TestResult{}, err
	}
	start := time.Now()
	db, tunnel, err := a.openProfile(p, dialect, a.passwordFor(p), a.sshPasswordFor(p), a.sshKeyPassphraseFor(p))
	if err != nil {
		return model.TestResult{}, mapError(err)
	}
	defer db.Close()
	if tunnel != nil {
		defer tunnel.Close()
	}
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
	database := p.Database
	if database == "" {
		database = p.Path
	}
	message := fmt.Sprintf("%s %s · %d ms", dialect.Name(), version, time.Since(start).Milliseconds())
	if p.SSHEnabled {
		message += " · via SSH " + p.SSHHost
	}
	return model.TestResult{
		OK: true, ServerVersion: version, Database: database,
		ReadOnly: p.ReadOnly, DurationMs: time.Since(start).Milliseconds(),
		Message: message,
	}, nil
}

// ParseConnectionURL parses a pasted connection URL into a profile draft.
// The password (if any) stays in backend memory behind a 10-minute draft
// token; it is never returned to the frontend or logged.
func (a *App) ParseConnectionURL(rawURL string) (model.ProfileDraft, error) {
	profile, password, err := drivers.ParseConnectionURL(rawURL)
	if err != nil {
		return model.ProfileDraft{}, mapError(err)
	}
	draft := model.ProfileDraft{Profile: profile, PasswordSet: password != ""}
	if password != "" {
		token, err := newSecretRef()
		if err != nil {
			return model.ProfileDraft{}, mapError(err)
		}
		a.mu.Lock()
		if a.drafts == nil {
			a.drafts = map[string]draftEntry{}
		}
		// Opportunistic cleanup of expired drafts.
		now := time.Now()
		for k, entry := range a.drafts {
			if now.After(entry.expires) {
				delete(a.drafts, k)
			}
		}
		a.drafts[token] = draftEntry{password: password, expires: now.Add(10 * time.Minute)}
		a.mu.Unlock()
		draft.DraftToken = token
		draft.Profile.DraftToken = token
		draft.Profile.HasPassword = true
	}
	draft.Profile.Password = ""
	return draft, nil
}

// PickSQLiteFile opens the native file picker for a SQLite database.
// Returns "" when the user cancels.
func (a *App) PickSQLiteFile() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("unavailable",
			"File picker is only available in the desktop window", "", true)
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open SQLite database",
		Filters: []runtime.FileFilter{
			{DisplayName: "SQLite databases (*.db;*.sqlite;*.sqlite3)", Pattern: "*.db;*.sqlite;*.sqlite3"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", mapError(err)
	}
	return path, nil // "" on cancel
}

// GetUIState returns the last-open profile/table/tab for restore.
func (a *App) GetUIState() (model.UIState, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.UIState{}, err
	}
	state, err := store.GetUIState()
	return state, mapError(err)
}

// SetUIState persists the last-open profile/table/tab.
func (a *App) SetUIState(state model.UIState) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.SetUIState(state))
}

// SecretStoreInfo reports whether passwords live in the OS keyring or the
// encrypted-file fallback (with a warning for the UI).
func (a *App) SecretStoreInfo() (model.SecretStoreInfo, error) {
	if a.secrets == nil {
		return model.SecretStoreInfo{}, model.NewError("storage_unavailable",
			"Secret storage could not be opened", "", true)
	}
	return a.secrets.Info(), nil
}

// --- Sessions ---

// establishSession opens the primary session and attaches a
// read replica when the profile links one.
func (a *App) establishSession(profile model.Profile) (*session, error) {
	sess, err := a.establishOne(profile)
	if err != nil {
		return nil, err
	}
	a.attachReplica(sess)
	return sess, nil
}

// establishOne opens a fresh DB handle (+ SSH tunnel when the
// profile uses one), pings it, and re-applies every read-only layer.
// Shared by ConnectProfile and ReconnectSession so a reconnect can
// never silently drop the tunnel or the read-only session lock.
func (a *App) establishOne(profile model.Profile) (*session, error) {
	dialect, err := dialectFor(profile)
	if err != nil {
		return nil, err
	}
	db, tunnel, err := a.openProfile(profile, dialect,
		a.storedSecret(profile), a.storedSSHSecret(profile),
		a.storedSSHKeyPassphrase(profile))
	if err != nil {
		return nil, mapError(err)
	}
	closeOnFail := func() {
		db.Close()
		if tunnel != nil {
			tunnel.Close()
		}
	}
	timeout := time.Duration(profile.ConnectTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		closeOnFail()
		return nil, mapError(err)
	}
	if profile.ReadOnly {
		// Layer 3 (session level): SQLite mode=ro / MySQL session
		// read-only connector / PG startup param already applied in
		// Open; ApplyReadOnly is belt-and-braces on this connection.
		if err := dialect.ApplyReadOnly(ctx, db); err != nil {
			closeOnFail()
			return nil, mapError(err)
		}
	}
	version, _ := dialect.ServerVersion(ctx, db)
	profile.Password, profile.DraftToken, profile.SSHPassword, profile.SSHKeyPassphrase = "", "", "", ""
	return &session{
		info: model.SessionInfo{
			ProfileID: profile.ID, ProfileName: profile.Name,
			Driver: dialect.Name(), ReadOnly: profile.ReadOnly, ServerVersion: version,
		},
		profile: profile, db: db, dialect: dialect,
		schema: schema.New(dialect, db), tunnel: tunnel,
	}, nil
}

func (a *App) ConnectProfile(profileID int64) (model.SessionInfo, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.SessionInfo{}, err
	}
	profile, err := store.GetProfile(profileID)
	if err != nil {
		return model.SessionInfo{}, mapError(err)
	}
	sess, err := a.establishSession(profile)
	if err != nil {
		a.recordTestOutcome(profile.ID, err)
		return model.SessionInfo{}, err
	}
	a.recordTestOutcome(profile.ID, nil)
	_ = store.TouchProfile(profile.ID)
	id := fmt.Sprintf("session-%d", a.counter.Add(1))
	sess.info.ID = id
	a.mu.Lock()
	a.sessions[id] = sess
	a.mu.Unlock()
	return sess.info, nil
}

// PingSession checks the live session with a short deadline. The
// frontend heartbeats remote sessions with it and treats a
// connection_lost error as "show the reconnect banner".
func (a *App) PingSession(sessionID string) error {
	s, err := a.getSession(sessionID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		return mapError(err)
	}
	return nil
}

// ReconnectSession re-establishes a dropped session in place: the old
// handle/tunnel are closed, a fresh connection (incl. SSH tunnel) is
// opened from the stored profile, read-only layers are re-applied,
// and the SAME session ID keeps working for the frontend. It never
// replays any statement — retry policy lives in the frontend and is
// read-only-only (internal/recovery).
func (a *App) ReconnectSession(sessionID string) (model.SessionInfo, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.SessionInfo{}, err
	}
	old, err := a.getSession(sessionID)
	if err != nil {
		return model.SessionInfo{}, err
	}
	profile, err := store.GetProfile(old.profile.ID)
	if err != nil {
		return model.SessionInfo{}, mapError(err)
	}
	fresh, err := a.establishSession(profile)
	if err != nil {
		a.recordTestOutcome(profile.ID, err)
		return model.SessionInfo{}, err
	}
	a.recordTestOutcome(profile.ID, nil)
	fresh.info.ID = sessionID
	a.mu.Lock()
	a.sessions[sessionID] = fresh
	a.mu.Unlock()
	a.clearStatsCache(sessionID)
	// Close the dropped handle after the swap so concurrent readers
	// either see the old (failing) or the new session, never a gap.
	_ = old.close()
	_ = store.TouchProfile(profile.ID)
	return fresh.info, nil
}

// RecoveryNote reports an app.db corruption recovery that happened at
// startup ("" when storage opened cleanly).
func (a *App) RecoveryNote() string {
	if a.store == nil {
		return ""
	}
	return a.store.RecoveryNote
}

func (a *App) Disconnect(sessionID string) error {
	a.mu.Lock()
	s, ok := a.sessions[sessionID]
	if !ok {
		a.mu.Unlock()
		return nil
	}
	delete(a.sessions, sessionID)
	a.mu.Unlock()
	a.clearStatsCache(sessionID)
	// Tunnel + replica lifecycles are tied to the session.
	return s.close()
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
	if req.PageSize <= 0 {
		req.PageSize = a.settings().DefaultPageSize
	}
	timeout := time.Duration(s.profile.QueryTimeoutSec) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	page, routedTo, note, err := runRead(s, routing.OpGrid, "",
		func(db *sql.DB, d drivers.Dialect) (model.Page, error) {
			if s.profile.ReadOnly {
				if err := drivers.RefreshReadOnly(ctx, db, d); err != nil {
					return model.Page{}, err
				}
			}
			return query.FetchPage(ctx, db, d, detail, req)
		})
	page.RoutedTo, page.RoutingNote = routedTo, note
	return page, mapError(err)
}

// RunQuery executes one statement and records it in history either way.
// The Settings result cap applies, and the effective timeout is the
// smaller of the profile and settings timeouts (a prod profile can
// stay strict even if the global setting is raised).
func (a *App) RunQuery(sessionID, sqlText string) (model.QueryResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.QueryResult{}, err
	}
	settings := a.settings()
	kind := s.dialect.Classify(sqlText)
	result, routedTo, note, runErr := runRead(s, routing.OpQuery, kind,
		func(db *sql.DB, d drivers.Dialect) (model.QueryResult, error) {
			return query.RunQueryCap(
				context.Background(), db, d, sqlText, s.profile.ReadOnly,
				effectiveTimeout(s.profile, settings), settings.ResultCap)
		})
	result.RoutedTo, result.RoutingNote = routedTo, note
	a.recordHistory(s, sqlText, result, runErr)
	if result.Kind == string(drivers.KindDDL) && runErr == nil {
		s.schema.Invalidate()
		a.clearStatsCache(sessionID)
	}
	return result, mapError(runErr)
}

// effectiveTimeout is min(profile, settings) over the positive values,
// defaulting to 30s.
func effectiveTimeout(profile model.Profile, settings model.Settings) time.Duration {
	timeout := time.Duration(0)
	for _, sec := range []int{profile.QueryTimeoutSec, settings.QueryTimeoutSec} {
		if sec <= 0 {
			continue
		}
		d := time.Duration(sec) * time.Second
		if timeout == 0 || d < timeout {
			timeout = d
		}
	}
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	return timeout
}

// settings returns the persisted settings, or defaults when storage is
// unavailable (settings must never block running a query).
func (a *App) settings() model.Settings {
	if store, err := a.requireStore(); err == nil {
		if settings, err := store.GetSettings(); err == nil {
			return settings
		}
	}
	return model.DefaultSettings()
}

// recordHistory writes one history entry for an executed statement,
// success or failure. History failures never fail the query itself.
func (a *App) recordHistory(s *session, sqlText string, result model.QueryResult, runErr error) {
	store, err := a.requireStore()
	if err != nil {
		return
	}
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

func (a *App) ListHistory(limit int) ([]model.HistoryEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	entries, err := store.ListHistory(limit)
	return entries, mapError(err)
}
