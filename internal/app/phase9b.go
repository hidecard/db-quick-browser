package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"dbquickbrowser/internal/filequery"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/nosql"
	"dbquickbrowser/internal/perfstats"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Phase 9 Group B bindings: Redis + MongoDB browsers (profile-ID
// based, stateless), file-query mode, performance dashboard and
// user/grants viewer. SQL Server is a normal SQL dialect wired in
// dialectFor. Safety: NoSQL mutations need an explicit confirm
// flag, read-only profiles are rejected before connecting, and
// every applied mutation writes an audit entry (key/collection
// names only, never values or document bodies).

// isNoSQLDriver reports whether a driver uses the Explore-tab
// browsers instead of a SQL session.
func isNoSQLDriver(driver string) bool {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "redis", "mongodb":
		return true
	}
	return false
}

// validateProfile normalises and validates a profile before save.
// SQL drivers and the NoSQL browsers share the profile shape;
// defaults (ports, schema, Redis DB index) are applied by storage.
func validateProfile(p model.Profile) (model.Profile, error) {
	p.Driver = strings.ToLower(strings.TrimSpace(p.Driver))
	if p.Driver == "" {
		p.Driver = "sqlite"
	}
	if p.Driver == "postgresql" {
		p.Driver = "postgres"
	}
	switch p.Driver {
	case "sqlite", "mysql", "postgres", "sqlserver", "redis", "mongodb":
	default:
		return p, model.NewError("unsupported_driver",
			"Unsupported driver: "+p.Driver+
				" (use sqlite, mysql, postgres, sqlserver, redis or mongodb)", "", false)
	}
	if p.Port < 0 || p.Port > 65535 {
		return p, model.NewError("invalid_profile",
			fmt.Sprintf("Port %d is out of range (1-65535)", p.Port), "", false)
	}
	switch strings.ToLower(strings.TrimSpace(p.TLSMode)) {
	case "", "disable", "preferred", "required":
		p.TLSMode = strings.ToLower(strings.TrimSpace(p.TLSMode))
	default:
		return p, model.NewError("invalid_profile",
			"Unknown TLS mode: "+p.TLSMode+" (use disable, preferred or required)", "", false)
	}
	if p.Driver == "redis" {
		if _, err := nosql.ParseRedisDB(p.Database); err != nil {
			return p, err
		}
	}
	if p.Driver == "sqlserver" && strings.TrimSpace(p.Schema) == "" {
		p.Schema = "dbo"
	}
	return p, nil
}

// testNoSQLConnection pings a Redis/MongoDB profile for
// TestConnection.
func (a *App) testNoSQLConnection(p model.Profile) (model.TestResult, error) {
	if p.SSHEnabled {
		return model.TestResult{}, model.NewError("invalid_ssh",
			"SSH tunnel is not available for Redis/MongoDB profiles yet", "", false)
	}
	timeout := time.Duration(p.ConnectTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	start := time.Now()
	var version string
	var err error
	if strings.EqualFold(p.Driver, "redis") {
		version, err = nosql.RedisPing(ctx, p, a.passwordFor(p))
	} else {
		version, err = nosql.MongoPing(ctx, p, a.passwordFor(p))
	}
	if err != nil {
		return model.TestResult{}, mapError(err)
	}
	database := p.Database
	if strings.EqualFold(p.Driver, "mongodb") {
		database = nosql.MongoDatabaseName(p)
	}
	if database == "" {
		database = "0"
	}
	return model.TestResult{
		OK: true, ServerVersion: version, Database: database,
		ReadOnly: p.ReadOnly, DurationMs: time.Since(start).Milliseconds(),
		Message: fmt.Sprintf("%s %s · %d ms",
			strings.ToLower(p.Driver), version, time.Since(start).Milliseconds()),
	}, nil
}

// loadNoSQLProfile loads a saved profile and checks its driver.
func (a *App) loadNoSQLProfile(profileID int64, driver string) (model.Profile, string, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.Profile{}, "", err
	}
	profile, err := store.GetProfile(profileID)
	if err != nil {
		return model.Profile{}, "", mapError(err)
	}
	if !strings.EqualFold(profile.Driver, driver) {
		return model.Profile{}, "", model.NewError("invalid_profile",
			fmt.Sprintf("Profile %q is a %s profile, not %s",
				profile.Name, profile.Driver, driver), "", false)
	}
	if profile.SSHEnabled {
		return model.Profile{}, "", model.NewError("invalid_ssh",
			"SSH tunnel is not available for Redis/MongoDB profiles yet", "", false)
	}
	return profile, a.storedSecret(profile), nil
}

func nosqlContext(p model.Profile) (context.Context, context.CancelFunc) {
	timeout := time.Duration(p.QueryTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return context.WithTimeout(context.Background(), timeout)
}

// guardNoSQLMutation enforces confirm + read-only before a write.
func guardNoSQLMutation(p model.Profile, confirm bool, what string) error {
	if p.ReadOnly {
		return model.NewError("read_only",
			"This connection is read-only — "+what+" is disabled", "", false)
	}
	if !confirm {
		return model.NewError("confirmation_required",
			"Confirmation required before "+what, "", false)
	}
	return nil
}

func (a *App) auditNoSQL(p model.Profile, kind, target, message string, affected int64) {
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: p.ID, ProfileName: p.Name, Table: target,
			Kind: kind, Affected: affected, SQLPreview: message,
		})
	}
}

// --- Redis bindings ---

func (a *App) RedisScan(profileID int64, pattern string, cursor uint64, count int) (model.RedisScanResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "redis")
	if err != nil {
		return model.RedisScanResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.RedisScan(ctx, profile, secret, pattern, cursor, count)
	return result, mapError(err)
}

func (a *App) RedisGetKey(profileID int64, key string) (model.RedisKeyDetail, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "redis")
	if err != nil {
		return model.RedisKeyDetail{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.RedisGetKey(ctx, profile, secret, key)
	return result, mapError(err)
}

func (a *App) RedisSetString(profileID int64, key, value string, confirm bool) (model.RedisMutationResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "redis")
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	if err := guardNoSQLMutation(profile, confirm, "setting a Redis key"); err != nil {
		return model.RedisMutationResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.RedisSetString(ctx, profile, secret, key, value)
	if err == nil {
		a.auditNoSQL(profile, "redis-set", key, result.Message, result.Affected)
	}
	return result, mapError(err)
}

func (a *App) RedisDeleteKey(profileID int64, key string, confirm bool) (model.RedisMutationResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "redis")
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	if err := guardNoSQLMutation(profile, confirm, "deleting a Redis key"); err != nil {
		return model.RedisMutationResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.RedisDeleteKey(ctx, profile, secret, key)
	if err == nil {
		a.auditNoSQL(profile, "redis-delete", key, result.Message, result.Affected)
	}
	return result, mapError(err)
}

// RedisSetTTL sets an expiry in seconds; ttlSeconds <= 0 removes
// the expiry (the key persists).
func (a *App) RedisSetTTL(profileID int64, key string, ttlSeconds int64, confirm bool) (model.RedisMutationResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "redis")
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	if err := guardNoSQLMutation(profile, confirm, "changing a Redis key expiry"); err != nil {
		return model.RedisMutationResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.RedisSetTTL(ctx, profile, secret, key, ttlSeconds)
	if err == nil {
		a.auditNoSQL(profile, "redis-ttl", key, result.Message, result.Affected)
	}
	return result, mapError(err)
}

// --- MongoDB bindings ---

func (a *App) MongoListCollections(profileID int64) ([]model.MongoCollectionInfo, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "mongodb")
	if err != nil {
		return nil, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.MongoListCollections(ctx, profile, secret)
	return result, mapError(err)
}

func (a *App) MongoFind(profileID int64, collection, filterJSON string, limit int) (model.MongoFindResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "mongodb")
	if err != nil {
		return model.MongoFindResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.MongoFind(ctx, profile, secret, collection, filterJSON, limit)
	return result, mapError(err)
}

func (a *App) MongoInsertDocument(profileID int64, collection, docJSON string, confirm bool) (model.MongoMutationResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "mongodb")
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	if err := guardNoSQLMutation(profile, confirm, "inserting a MongoDB document"); err != nil {
		return model.MongoMutationResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.MongoInsertDocument(ctx, profile, secret, collection, docJSON)
	if err == nil {
		a.auditNoSQL(profile, "mongo-insert", collection, result.Message, result.Affected)
	}
	return result, mapError(err)
}

// MongoUpdateDocument: idJSON is the _id as a JSON value
// ("abc", 123, or {"$oid": "..."}); docJSON is wrapped in $set
// unless it already contains $-operators.
func (a *App) MongoUpdateDocument(profileID int64, collection, idJSON, docJSON string, confirm bool) (model.MongoMutationResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "mongodb")
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	if err := guardNoSQLMutation(profile, confirm, "updating a MongoDB document"); err != nil {
		return model.MongoMutationResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.MongoUpdateDocument(ctx, profile, secret, collection, idJSON, docJSON)
	if err == nil {
		a.auditNoSQL(profile, "mongo-update", collection, result.Message, result.Affected)
	}
	return result, mapError(err)
}

func (a *App) MongoDeleteDocument(profileID int64, collection, idJSON string, confirm bool) (model.MongoMutationResult, error) {
	profile, secret, err := a.loadNoSQLProfile(profileID, "mongodb")
	if err != nil {
		return model.MongoMutationResult{}, err
	}
	if err := guardNoSQLMutation(profile, confirm, "deleting a MongoDB document"); err != nil {
		return model.MongoMutationResult{}, err
	}
	ctx, cancel := nosqlContext(profile)
	defer cancel()
	result, err := nosql.MongoDeleteDocument(ctx, profile, secret, collection, idJSON)
	if err == nil {
		a.auditNoSQL(profile, "mongo-delete", collection, result.Message, result.Affected)
	}
	return result, mapError(err)
}

// --- File-query mode ---

// PickDataFile opens the native picker for a Parquet/CSV/JSON
// data file. Returns "" when the user cancels.
func (a *App) PickDataFile() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("unavailable",
			"File picker is only available in the desktop window", "", true)
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open data file (Parquet, CSV, JSON)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Data files (*.parquet;*.csv;*.tsv;*.json;*.ndjson;*.jsonl)",
				Pattern: "*.parquet;*.pq;*.csv;*.tsv;*.json;*.ndjson;*.jsonl"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", mapError(err)
	}
	return path, nil
}

// OpenDataFile imports a Parquet/CSV/JSON file into a temporary
// SQLite database and saves a read-only SQLite profile for it
// ("File: <name>", group "Data files"). The frontend connects
// ProfileID and opens Table like any other profile. Temp files
// live under the OS temp dir and are left for the OS to clean;
// deleting the profile does not delete the temp file.
func (a *App) OpenDataFile(path string) (model.DataFileResult, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.DataFileResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	result, err := filequery.Open(ctx, path, "")
	if err != nil {
		return model.DataFileResult{}, mapError(err)
	}
	profile, err := store.SaveProfile(model.Profile{
		Name:     "File: " + filepath.Base(path),
		Driver:   "sqlite",
		Path:     result.TempDbPath,
		Group:    "Data files",
		Color:    "local",
		ReadOnly: true,
	})
	if err != nil {
		return result, model.NewError("internal",
			"File imported to "+result.TempDbPath+" but saving its profile failed",
			err.Error(), true)
	}
	result.ProfileID = profile.ID
	result.Profile = profile
	a.auditNoSQL(profile, "file-import", result.Table,
		fmt.Sprintf("Imported %s (%s, %d rows) into temporary SQLite %s",
			filepath.Base(path), result.Format, result.RowCount, result.TempDbPath),
		result.RowCount)
	return result, nil
}

// --- Performance + grants ---

// GetPerfStats returns the performance dashboard payload for a
// live SQL session. Sections that fail become notes, not errors.
func (a *App) GetPerfStats(sessionID string) (model.PerfStats, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.PerfStats{}, err
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var historySlow []model.PerfSlowQuery
	if store, err := a.requireStore(); err == nil {
		if entries, err := store.ListHistory(500); err == nil {
			historySlow = perfstats.HistorySlow(entries)
		}
	}
	stats := perfstats.Collect(ctx, s.db, s.dialect, s.profile,
		s.info.ServerVersion, historySlow)
	stats.DurationMs = time.Since(start).Milliseconds()
	return stats, nil
}

// ListUsersGrants returns database users/roles and grant
// summaries for a live SQL session (read-only; SQLite reports
// supported=false).
func (a *App) ListUsersGrants(sessionID string) (model.UsersGrantsResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.UsersGrantsResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return perfstats.UsersGrants(ctx, s.db, s.dialect), nil
}
