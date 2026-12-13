package app

import (
	"context"
	sqldb "database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/aiassist"
	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/explain"
	"dbquickbrowser/internal/fakedata"
	"dbquickbrowser/internal/jsonutil"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/routing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Phase 6 bound methods: query explain plans, fake-data generation,
// the AI assistant and the JSON validator.

// fakeJobID is the fixed cancellation-registry key for fake-data
// generation (the contract has CancelFakeGeneration() with no job
// ID, so at most one generation is cancellable at a time; starting a
// new one cancels the previous).
const fakeJobID = "fake-generation"

// aiSettingsKey is the settings-table key holding {baseUrl, model}
// JSON. The API key lives only in the secrets store
// (aiassist.SecretRef), never in app.db.
const aiSettingsKey = "aiSettings"

// ExplainQuery explains one statement on a session. analyze=true
// executes it for actual timings and is only allowed for a single
// SELECT; a plain EXPLAIN never executes and is allowed on read-only
// sessions (including for mutations, with a warning). The effective
// query timeout (min of profile/settings) applies.
func (a *App) ExplainQuery(sessionID, sql string, analyze bool) (model.ExplainResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ExplainResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(),
		effectiveTimeout(s.profile, a.settings()))
	defer cancel()
	result, routedTo, note, err := runRead(s, routing.OpExplain,
		s.dialect.Classify(sql),
		func(db *sqldb.DB, d drivers.Dialect) (model.ExplainResult, error) {
			// A replica connection is read-only even when the
			// primary profile is writable (Oracle PLAN_TABLE).
			readOnly := s.profile.ReadOnly || routedToIsReplica(db, s)
			return explain.Explain(ctx, db, d, sql, analyze, readOnly)
		})
	if err != nil {
		return model.ExplainResult{}, jobError(ctx, err)
	}
	result.RoutedTo, result.RoutingNote = routedTo, note
	return result, nil
}

// PreviewFakeRows resolves the column plans for req.Table (inference
// applied, FK columns sampling real parent keys) and returns up to
// 10 generated rows without inserting. Allowed on read-only sessions.
func (a *App) PreviewFakeRows(req model.FakeRequest) (model.FakePreview, error) {
	s, err := a.getSession(req.SessionID)
	if err != nil {
		return model.FakePreview{}, err
	}
	detail, err := s.schema.Describe(context.Background(), req.Table)
	if err != nil {
		return model.FakePreview{}, mapError(err)
	}
	locale, err := a.resolveFakerLocale(req.Locale)
	if err != nil {
		return model.FakePreview{}, err
	}
	ctx, cancel := s.queryContext()
	defer cancel()
	preview, err := fakedata.PreviewWithLocale(ctx, s.db, s.dialect, detail, req, locale)
	if err != nil {
		return model.FakePreview{}, jobError(ctx, err)
	}
	return preview, nil
}

// GenerateFakeRows inserts req.Count fake rows in one transaction.
// Read-only sessions are rejected before anything runs. Progress is
// emitted on "fake:progress" as {done, total};
// CancelFakeGeneration aborts and rolls everything back. A
// successful generation writes an audit entry and clears the
// column-stats cache.
func (a *App) GenerateFakeRows(req model.FakeRequest) (model.FakeResult, error) {
	s, err := a.getSession(req.SessionID)
	if err != nil {
		return model.FakeResult{}, err
	}
	if s.profile.ReadOnly {
		return model.FakeResult{}, model.NewError("read_only",
			"This connection is read-only — fake-data generation is disabled",
			"", false)
	}
	detail, err := s.schema.Describe(context.Background(), req.Table)
	if err != nil {
		return model.FakeResult{}, mapError(err)
	}
	ctx, unregister := a.registerCancel(fakeJobID)
	defer unregister()

	var lastEmit time.Time
	progress := func(done, total int) {
		if a.ctx == nil {
			return
		}
		if done < total && time.Since(lastEmit) < 100*time.Millisecond {
			return
		}
		lastEmit = time.Now()
		runtime.EventsEmit(a.ctx, "fake:progress",
			map[string]any{"done": done, "total": total})
	}
	locale, err := a.resolveFakerLocale(req.Locale)
	if err != nil {
		return model.FakeResult{}, err
	}
	result, err := fakedata.GenerateWithLocale(ctx, s.db, s.dialect, detail, req,
		s.profile.ReadOnly, progress, locale)
	if err != nil {
		return model.FakeResult{}, jobError(ctx, err)
	}
	a.clearStatsCache(req.SessionID)
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID:   s.profile.ID,
			ProfileName: s.profile.Name,
			Table:       req.Table,
			Kind:        "insert",
			Affected:    int64(result.Inserted),
			SQLPreview: fmt.Sprintf("Fake data into %s (%d rows, seed %d)",
				req.Table, result.Inserted, req.Seed),
		})
	}
	return result, nil
}

// CancelFakeGeneration cancels the running fake-data generation, if
// any. Harmless when nothing is running.
func (a *App) CancelFakeGeneration() error {
	a.cancelByID(fakeJobID)
	return nil
}

// --- AI assistant ---

type storedAISettings struct {
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
}

// GetAISettings returns the saved AI configuration. The API key is
// never returned; HasKey only reports whether one is stored. Before
// anything is saved, BaseURL defaults to the OpenAI endpoint and
// Model is empty.
func (a *App) GetAISettings() (model.AISettings, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.AISettings{}, err
	}
	settings := model.AISettings{BaseURL: aiassist.DefaultBaseURL}
	if raw := store.GetSetting(aiSettingsKey, ""); raw != "" {
		var stored storedAISettings
		if err := json.Unmarshal([]byte(raw), &stored); err == nil {
			if stored.BaseURL != "" {
				settings.BaseURL = stored.BaseURL
			}
			settings.Model = stored.Model
		}
	}
	settings.HasKey = a.aiAPIKey() != ""
	return settings, nil
}

// SaveAISettings persists baseUrl/model in the settings table and a
// non-blank API key in the secrets store (blank keeps the existing
// key). An empty BaseURL resets to the default endpoint.
func (a *App) SaveAISettings(req model.SaveAISettingsRequest) (model.AISettings, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.AISettings{}, err
	}
	baseURL := strings.TrimSpace(req.BaseURL)
	if baseURL == "" {
		baseURL = aiassist.DefaultBaseURL
	}
	baseURL, err = aiassist.ValidateBaseURL(baseURL)
	if err != nil {
		return model.AISettings{}, err
	}
	if req.APIKey != "" {
		if a.secrets == nil {
			return model.AISettings{}, model.NewError("storage_unavailable",
				"Secret storage could not be opened", "", true)
		}
		if err := a.secrets.Set(aiassist.SecretRef, req.APIKey); err != nil {
			return model.AISettings{}, model.NewError("secret_store_failed",
				"Could not store the API key securely", err.Error(), true)
		}
	}
	raw, err := json.Marshal(storedAISettings{
		BaseURL: baseURL, Model: strings.TrimSpace(req.Model),
	})
	if err != nil {
		return model.AISettings{}, mapError(err)
	}
	if err := store.SetSetting(aiSettingsKey, string(raw)); err != nil {
		return model.AISettings{}, mapError(err)
	}
	return a.GetAISettings()
}

// aiAPIKey returns the stored API key, "" when none/unavailable.
func (a *App) aiAPIKey() string {
	if a.secrets == nil {
		return ""
	}
	key, err := a.secrets.Get(aiassist.SecretRef)
	if err != nil {
		return ""
	}
	return key
}

// AskAI asks the configured OpenAI-compatible provider for SQL
// against the session's schema. Only schema metadata (table/column
// names, types, PK/FK) is sent — never row data. The returned SQL is
// not executed.
func (a *App) AskAI(req model.AIRequest) (model.AIResponse, error) {
	s, err := a.getSession(req.SessionID)
	if err != nil {
		return model.AIResponse{}, err
	}
	settings, err := a.GetAISettings()
	if err != nil {
		return model.AIResponse{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	erd, err := compare.ERD(ctx, s.schema)
	if err != nil {
		return model.AIResponse{}, mapError(err)
	}
	client := &aiassist.Client{}
	response, err := client.Ask(ctx, aiassist.Config{
		BaseURL: settings.BaseURL,
		Model:   settings.Model,
		APIKey:  a.aiAPIKey(),
	}, s.dialect.Name(), aiassist.SchemaSummary(erd.Tables), req.Question)
	if err != nil {
		return model.AIResponse{}, mapError(err)
	}
	return response, nil
}

// ValidateJSON validates one JSON text (1 MB cap) and returns the
// error position plus formatted/minified forms. It needs no session.
func (a *App) ValidateJSON(text string) model.ValidateJSONResult {
	return jsonutil.Validate(text)
}
