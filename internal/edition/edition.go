// Package edition is the open-core extension boundary.
//
// Everything released through v1.0.0 is Community edition, MIT
// licensed, free forever. It is listed in CommunityFeatures and
// CanUse always returns true for it: no licence, expiry or module
// state can ever gate an existing feature.
//
// Future Professional capability must be genuinely new code. It
// plugs in as a Module (source-available under pro/, under a
// commercial licence — see pro/LICENSE) and is usable only when
// BOTH the module is registered AND a valid offline licence entitles
// the feature. Without a licence the app is fully functional
// Community edition; no existing feature is ever gated.
package edition

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Edition names. Community is the default and the fallback for any
// missing, invalid or expired licence.
const (
	Community    = "community"
	Professional = "professional"
	Team         = "team"
)

// Feature describes one capability and the edition it belongs to.
type Feature struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Edition     string `json:"edition"` // community | professional | team
	Since       string `json:"since"`   // release that introduced it, or "future"
}

// CommunityFeatures is every capability shipped through v1.0.0.
// These stay free MIT forever; never move an entry out of this list.
func CommunityFeatures() []Feature {
	return []Feature{
		{"connections-explorer", "Connections & Explorer", "Connection manager, SSH/TLS, explorer tree, inspector", Community, "v1.0.0"},
		{"sql-studio", "SQL Studio", "Editor, tabs, parameters, transactions, explain", Community, "v1.0.0"},
		{"schema-designer", "Schema Designer", "Visual ERD designer with draft changes", Community, "v1.0.0"},
		{"query-builder", "Visual Query Builder", "Drag-and-drop query construction", Community, "v1.0.0"},
		{"schema-diff", "Schema Comparison", "Visual diff and comparison reports", Community, "v1.0.0"},
		{"migration-studio", "Migration Studio", "Generate, preview, validate, execute, verify, history", Community, "v1.0.0"},
		{"data-studio", "Data Studio", "Grid editing, import/export incl. Parquet", Community, "v1.0.0"},
		{"performance", "Performance Analyzer", "Explain plans, index advice, bottleneck evidence", Community, "v1.0.0"},
		{"data-engineering", "Data Engineering", "Pipelines with mapping, validation, batch runs", Community, "v1.0.0"},
		{"testing-studio", "Testing Studio", "Schema/data assertions and seed generation", Community, "v1.0.0"},
		{"backup-restore", "Backup & Restore", "Encrypted backup, verify, restore test", Community, "v1.0.0"},
		{"projects", "Projects", "Git-friendly project workspaces", Community, "v1.0.0"},
		{"cli", "dbes CLI", "Automation CLI with JSON output and exit codes", Community, "v1.0.0"},
		{"safety", "Safety model", "Read-only locks, SQL preview/confirm, audit log", Community, "v1.0.0"},
	}
}

// FutureProfessionalFeatures are candidates for genuinely new paid
// capability; listing them reserves feature IDs for licence files.
// "audit-export" is now provided by the source-available
// pro/auditexport module (registered by the app/CLI, usable only
// with a Professional licence entitling it); the rest do not exist
// yet and are NOT available in this build.
func FutureProfessionalFeatures() []Feature {
	return []Feature{
		{"team-review", "Team review & approval", "Second-person approval for production migrations", Team, "future"},
		{"sso", "SSO (OIDC/SAML)", "Organisation single sign-on and provisioning", Team, "future"},
		{"audit-export", "Audit Export & Compliance", "Hash-chained compliance export (HTML/CSV/JSON + signed manifest) with chain verification and scheduled evidence exports", Professional, "post-v1.0.0"},
		{"compliance-reports", "Compliance report packs", "Scheduled evidence exports", Professional, "future"},
		{"managed-deployment", "Managed deployment", "Silent install, pre-seeded config, fleet reporting", Professional, "future"},
		{"priority-support", "Priority support", "Support SLA and onboarding", Professional, "future"},
	}
}

func isCommunity(id string) bool {
	for _, f := range CommunityFeatures() {
		if f.ID == id {
			return true
		}
	}
	return false
}

// Module is a Professional extension. A module registers the new
// features it provides; it must not re-implement or shadow a
// Community feature.
type Module interface {
	ID() string
	Features() []Feature
}

// Registry tracks registered modules plus the current licence
// entitlement. The zero value is a valid Community registry.
type Registry struct {
	mu       sync.RWMutex
	modules  map[string]Module
	features map[string]Feature // module-provided, by feature ID
	edition  string
	licensed map[string]bool
}

// NewRegistry returns an empty Community registry.
func NewRegistry() *Registry {
	return &Registry{
		modules:  map[string]Module{},
		features: map[string]Feature{},
		edition:  Community,
		licensed: map[string]bool{},
	}
}

// Register adds a module. It rejects duplicate modules, duplicate
// feature IDs, and any attempt to shadow a Community feature.
func (r *Registry) Register(m Module) error {
	if m == nil || strings.TrimSpace(m.ID()) == "" {
		return fmt.Errorf("edition: module with empty ID")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.modules == nil {
		r.modules = map[string]Module{}
		r.features = map[string]Feature{}
	}
	if _, dup := r.modules[m.ID()]; dup {
		return fmt.Errorf("edition: module %q already registered", m.ID())
	}
	for _, f := range m.Features() {
		if isCommunity(f.ID) {
			return fmt.Errorf("edition: module %q may not shadow Community feature %q", m.ID(), f.ID)
		}
		if _, dup := r.features[f.ID]; dup {
			return fmt.Errorf("edition: feature %q already provided by another module", f.ID)
		}
		if f.Edition == Community {
			return fmt.Errorf("edition: module feature %q must not claim Community edition", f.ID)
		}
	}
	r.modules[m.ID()] = m
	for _, f := range m.Features() {
		r.features[f.ID] = f
	}
	return nil
}

// SetEntitlement applies a verified licence (or clears it back to
// Community when valid is false). Callers must only pass valid=true
// after signature + expiry verification (internal/license).
func (r *Registry) SetEntitlement(editionName string, featureIDs []string, valid bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !valid || (editionName != Professional && editionName != Team) {
		r.edition = Community
		r.licensed = map[string]bool{}
		return
	}
	r.edition = editionName
	r.licensed = map[string]bool{}
	for _, id := range featureIDs {
		r.licensed[id] = true
	}
}

// Edition returns the effective edition name.
func (r *Registry) Edition() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.edition == "" {
		return Community
	}
	return r.edition
}

// CanUse reports whether a feature is usable right now. Community
// features are always usable. Module features need the module
// registered AND a licence entitlement. Unknown features: false.
func (r *Registry) CanUse(featureID string) bool {
	if isCommunity(featureID) {
		return true
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, provided := r.features[featureID]
	return provided && r.licensed[featureID]
}

// Features returns Community features plus module-provided features,
// sorted by edition then ID, for display in Settings/docs.
func (r *Registry) Features() []Feature {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := CommunityFeatures()
	for _, f := range r.features {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Edition != out[j].Edition {
			return out[i].Edition < out[j].Edition
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Default is the process-wide registry the app uses. Professional
// modules register into it (the in-repo source-available
// pro/auditexport module registers from the app/CLI layer); a module
// alone entitles nothing without a verified licence.
var Default = NewRegistry()

// RegisterModule registers a module into Default. It panics on a
// registration error, like database/sql driver registration: a
// misconfigured build variant should fail loudly at startup, while
// the Community build never calls it.
func RegisterModule(m Module) {
	if err := Default.Register(m); err != nil {
		panic(err)
	}
}
