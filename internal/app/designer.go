package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/designer"
	"dbquickbrowser/internal/model"
)

// Studio Phase 4 bound methods: Schema Designer. The canvas works on a
// draft Diagram; the live database changes only through
// ApplyDiagramDraft (server-side re-plan + validation + destructive
// confirm + audit, rejected on read-only connections).

func (a *App) designerLive(s *session) ([]model.TableDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	details, err := compare.Capture(ctx, s.schema)
	if err != nil {
		return nil, mapError(err)
	}
	return details, nil
}

// LoadDiagram reverse-engineers the connected schema into a draft
// diagram (tables, columns, PK/FK/unique/index, layered layout).
func (a *App) LoadDiagram(sessionID string) (model.Diagram, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.Diagram{}, err
	}
	details, err := a.designerLive(s)
	if err != nil {
		return model.Diagram{}, err
	}
	diagram := designer.FromDetails(details, s.dialect.Name())
	diagram.ProfileID = s.profile.ID
	diagram.Name = s.profile.Name + " schema"
	return diagram, nil
}

// PreviewDiagramDraft validates a draft against the live schema and
// returns the generated DDL + change list. Allowed on read-only
// sessions; ApplyDiagramDraft is the gate.
func (a *App) PreviewDiagramDraft(sessionID string, diagram model.Diagram) (model.DraftPreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.DraftPreview{}, err
	}
	live, err := a.designerLive(s)
	if err != nil {
		return model.DraftPreview{}, err
	}
	return designer.Preview(s.dialect, diagram, live, s.profile.ReadOnly), nil
}

// ApplyDiagramDraft applies a draft in one transaction where the
// dialect supports transactional DDL. Optionally captures a schema
// snapshot first (version-history checkpoint). Success writes an audit
// entry and invalidates schema/stats caches.
func (a *App) ApplyDiagramDraft(sessionID string, req model.DraftApplyRequest) (model.DraftApplyResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.DraftApplyResult{}, err
	}
	if s.profile.ReadOnly {
		return model.DraftApplyResult{}, model.NewError("read_only",
			"This connection is read-only — designer changes cannot be applied", "", false)
	}
	live, err := a.designerLive(s)
	if err != nil {
		return model.DraftApplyResult{}, err
	}
	var snapshot model.SchemaSnapshotMeta
	if req.SnapshotBefore {
		name := fmt.Sprintf("Before designer apply %s", time.Now().UTC().Format("2006-01-02 15:04"))
		snapshot, err = a.CaptureSchemaSnapshot(sessionID, name)
		if err != nil {
			return model.DraftApplyResult{}, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(),
		effectiveTimeout(s.profile, a.settings()))
	defer cancel()
	preview, result, err := designer.Apply(ctx, s.db, s.dialect, req.Diagram, live,
		s.profile.ReadOnly, req.ConfirmText)
	if err != nil {
		// Audit partial applies on non-transactional dialects too:
		// statements that implicitly committed are real changes.
		if result.Statements > 0 {
			if store, serr := a.requireStore(); serr == nil {
				_ = store.AddAudit(model.AuditEntry{
					ProfileID: s.profile.ID, ProfileName: s.profile.Name,
					Table: "schema designer", Kind: "designer-partial",
					Affected:   int64(result.Statements),
					SQLPreview: strings.Join(preview.Statements, "\n"),
				})
			}
			s.schema.Invalidate()
			a.clearStatsCache(sessionID)
		}
		return result, mapError(err)
	}
	result.SnapshotID = snapshot.ID
	result.SnapshotName = snapshot.Name
	s.schema.Invalidate()
	a.clearStatsCache(sessionID)
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: s.profile.ID, ProfileName: s.profile.Name,
			Table: "schema designer", Kind: "designer",
			Affected:   int64(result.Statements),
			SQLPreview: strings.Join(preview.Statements, "\n"),
		})
	}
	return result, nil
}

// GenerateDiagramSQL renders a diagram as CREATE TABLE/INDEX SQL for
// the chosen dialect (export/copy only, never executed here).
func (a *App) GenerateDiagramSQL(diagram model.Diagram, dialect string) (model.DiagramSQL, error) {
	result, err := designer.GenerateSQL(dialect, diagram)
	return result, mapError(err)
}

// SaveDiagram persists a diagram layout + draft in app.db.
func (a *App) SaveDiagram(diagram model.Diagram) (model.Diagram, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.Diagram{}, err
	}
	saved, err := store.SaveDiagram(diagram)
	return saved, mapError(err)
}

// ListDiagrams lists saved diagrams for a profile (0 = all).
func (a *App) ListDiagrams(profileID int64) ([]model.SavedDiagram, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	list, err := store.ListDiagrams(profileID)
	return list, mapError(err)
}

// GetDiagram loads one saved diagram.
func (a *App) GetDiagram(id int64) (model.Diagram, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.Diagram{}, err
	}
	diagram, err := store.GetDiagram(id)
	return diagram, mapError(err)
}

// DeleteDiagram removes one saved diagram.
func (a *App) DeleteDiagram(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteDiagram(id))
}
