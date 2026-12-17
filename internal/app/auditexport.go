package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dbquickbrowser/internal/edition"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/version"
	"dbquickbrowser/pro/auditexport"
)

// Audit Export & Compliance (Professional, pro/auditexport). The
// audit log + hash chain are Community core; export and chain
// verification require a Professional licence entitling
// "audit-export". Status counts and preview counts are licence-free
// (upsell-safe); ListAudit always works.

func init() {
	auditexport.Register()
}

const auditExportPolicyKey = "audit_export_policy"

func professionalRequired() error {
	return model.NewError("professional_required",
		"Audit Export & Compliance is a Professional feature",
		"Import a Professional licence entitling audit-export in Settings > Edition. "+
			"The audit log itself stays fully readable without a licence.", false)
}

// auditExportEntitled refreshes entitlement from the stored licence
// and reports whether audit-export is usable (module + licence).
func (a *App) auditExportEntitled() (model.EditionStatus, bool) {
	auditexport.Register()
	status := a.editionStatus()
	return status, edition.Default.CanUse(auditexport.FeatureID)
}

func (a *App) auditEntries() ([]model.AuditEntry, bool, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, false, err
	}
	entries, truncated, err := store.ListAllAuditAscending()
	if err != nil {
		return nil, false, mapError(err)
	}
	return entries, truncated, nil
}

// GetAuditExportStatus reports entitlement, counts and chain state.
// Licence-free: it reveals counts only, never entry contents.
func (a *App) GetAuditExportStatus() (model.AuditExportStatus, error) {
	editionStatus, entitled := a.auditExportEntitled()
	entries, truncated, err := a.auditEntries()
	if err != nil {
		return model.AuditExportStatus{}, err
	}
	chain := auditexport.VerifyChain(entries)
	return model.AuditExportStatus{
		Entitled:        entitled,
		Edition:         editionStatus.Edition,
		TotalEntries:    chain.Total,
		ChainedEntries:  chain.Chained,
		PreChainEntries: chain.PreChain,
		ChainValid:      chain.Valid,
		ChainMessage:    chain.Message,
		Truncated:       truncated,
	}, nil
}

// PreviewAuditExport counts entries matching filter. Licence-free
// (counts only); ExportAuditCompliance enforces the entitlement.
func (a *App) PreviewAuditExport(filter model.AuditExportFilter) (model.AuditExportPreview, error) {
	_, entitled := a.auditExportEntitled()
	entries, truncated, err := a.auditEntries()
	if err != nil {
		return model.AuditExportPreview{}, err
	}
	matching, err := auditexport.ApplyFilter(entries, filter)
	if err != nil {
		return model.AuditExportPreview{}, model.NewError("invalid_filter", err.Error(), "", true)
	}
	preview := model.AuditExportPreview{
		Entitled: entitled, TotalEntries: len(entries),
		MatchingEntries: len(matching), Truncated: truncated,
	}
	// Chained/pre-chain among matching: an entry is pre-chain when it
	// has no hash and precedes the first hashed entry in the full log.
	firstHashedID := int64(0)
	for _, e := range entries {
		if e.EntryHash != "" {
			firstHashedID = e.ID
			break
		}
	}
	for _, e := range matching {
		if e.EntryHash != "" {
			preview.ChainedEntries++
		} else if firstHashedID == 0 || e.ID < firstHashedID {
			preview.PreChainEntries++
		}
	}
	return preview, nil
}

// VerifyAuditChain verifies the full audit hash chain. Professional.
func (a *App) VerifyAuditChain() (model.AuditChainVerification, error) {
	if _, entitled := a.auditExportEntitled(); !entitled {
		return model.AuditChainVerification{}, professionalRequired()
	}
	entries, truncated, err := a.auditEntries()
	if err != nil {
		return model.AuditChainVerification{}, err
	}
	chain := auditexport.VerifyChain(entries)
	chain.Truncated = truncated
	if truncated {
		chain.Message += " Note: the log exceeded the export cap; only the first entries were checked."
	}
	return chain, nil
}

// ExportAuditCompliance builds the compliance bundle (HTML/CSV/JSON +
// manifest) for the frontend to download. Professional.
func (a *App) ExportAuditCompliance(filter model.AuditExportFilter, redactLiterals bool) (model.AuditExportResult, error) {
	editionStatus, entitled := a.auditExportEntitled()
	if !entitled {
		return model.AuditExportResult{}, professionalRequired()
	}
	entries, truncated, err := a.auditEntries()
	if err != nil {
		return model.AuditExportResult{}, err
	}
	bundle, err := auditexport.Export(entries, filter, auditexport.Options{
		RedactLiterals:  redactLiterals,
		Edition:         editionStatus.Edition,
		ExporterVersion: version.Current,
		Truncated:       truncated,
	})
	if err != nil {
		return model.AuditExportResult{}, model.NewError("invalid_filter", err.Error(), "", true)
	}
	result := model.AuditExportResult{
		EntryCount:   bundle.Manifest.EntryCount,
		ManifestHash: bundle.Manifest.ManifestHash,
		ChainValid:   bundle.Manifest.Chain.Valid,
		ChainMessage: bundle.Manifest.Chain.Message,
	}
	for _, f := range bundle.Files {
		result.Files = append(result.Files, model.AuditExportFile{
			Name: f.Name, Content: string(f.Content),
		})
	}
	return result, nil
}

// --- Scheduled export policy ---

// GetAuditExportPolicy returns the persisted policy (defaults when
// never set). Licence-free to read/configure; the runner enforces
// the entitlement, so enabling without a licence simply never runs.
func (a *App) GetAuditExportPolicy() (model.AuditExportPolicy, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.AuditExportPolicy{}, err
	}
	policy := model.DefaultAuditExportPolicy()
	if raw := store.GetSetting(auditExportPolicyKey, ""); raw != "" {
		// A corrupt setting falls back to defaults rather than
		// breaking Settings; the next Set overwrites it.
		_ = json.Unmarshal([]byte(raw), &policy)
	}
	return policy, nil
}

func (a *App) saveAuditExportPolicy(policy model.AuditExportPolicy) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		return mapError(err)
	}
	return mapError(store.SetSetting(auditExportPolicyKey, string(raw)))
}

// SetAuditExportPolicy validates and persists the policy. LastRunAt
// is runner-owned and preserved from the stored policy.
func (a *App) SetAuditExportPolicy(policy model.AuditExportPolicy) (model.AuditExportPolicy, error) {
	policy.Frequency = strings.ToLower(strings.TrimSpace(policy.Frequency))
	if policy.Frequency != "daily" && policy.Frequency != "weekly" {
		return model.AuditExportPolicy{}, model.NewError("invalid_policy",
			"Frequency must be daily or weekly", "", true)
	}
	if policy.RetentionDays < 0 || policy.RetentionDays > 3650 {
		return model.AuditExportPolicy{}, model.NewError("invalid_policy",
			"Retention must be between 0 (keep forever) and 3650 days", "", true)
	}
	current, err := a.GetAuditExportPolicy()
	if err != nil {
		return model.AuditExportPolicy{}, err
	}
	policy.LastRunAt = current.LastRunAt
	if err := a.saveAuditExportPolicy(policy); err != nil {
		return model.AuditExportPolicy{}, err
	}
	return policy, nil
}

// RunDueAuditExport is the app-open check: when entitled, enabled
// and due, it writes a full bundle to
// <dataDir>/audit-exports/<YYYY-MM-DD>/ (dirs 0750, files 0600),
// prunes export folders older than the retention, and records
// LastRunAt. Not entitled / disabled / not due is not an error.
func (a *App) RunDueAuditExport() (model.AuditExportRunResult, error) {
	return a.runDueAuditExport(time.Now())
}

func (a *App) runDueAuditExport(now time.Time) (model.AuditExportRunResult, error) {
	policy, err := a.GetAuditExportPolicy()
	if err != nil {
		return model.AuditExportRunResult{}, err
	}
	result := model.AuditExportRunResult{LastRunAt: policy.LastRunAt}
	if !policy.Enabled {
		result.Reason = "Scheduled audit export is disabled."
		return result, nil
	}
	editionStatus, entitled := a.auditExportEntitled()
	if !entitled {
		result.Reason = "Professional licence required; scheduled audit export did not run."
		return result, nil
	}
	interval := 24 * time.Hour
	if policy.Frequency == "weekly" {
		interval = 7 * 24 * time.Hour
	}
	if policy.LastRunAt != "" {
		if last, err := time.Parse(time.RFC3339, policy.LastRunAt); err == nil &&
			now.Sub(last) < interval {
			result.Reason = "Scheduled audit export is not due yet."
			return result, nil
		}
	}
	store, err := a.requireStore()
	if err != nil {
		return result, err
	}
	entries, truncated, err := a.auditEntries()
	if err != nil {
		return result, err
	}
	bundle, err := auditexport.Export(entries, model.AuditExportFilter{}, auditexport.Options{
		RedactLiterals:  policy.RedactLiterals,
		Edition:         editionStatus.Edition,
		ExporterVersion: version.Current,
		GeneratedAt:     now,
		Truncated:       truncated,
	})
	if err != nil {
		return result, mapError(err)
	}
	base := filepath.Join(filepath.Dir(store.Path()), "audit-exports")
	dir := filepath.Join(base, now.UTC().Format("2006-01-02"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return result, mapError(err)
	}
	for _, f := range bundle.Files {
		// Bundle file names are fixed constants, never user input.
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Content, 0o600); err != nil { // #nosec G703 -- fixed bundle names under the app data dir
			return result, mapError(err)
		}
	}
	pruned, err := pruneAuditExports(base, policy.RetentionDays, now)
	if err != nil {
		return result, mapError(err)
	}
	policy.LastRunAt = now.UTC().Format(time.RFC3339)
	if err := a.saveAuditExportPolicy(policy); err != nil {
		return result, err
	}
	result.Ran = true
	result.Directory = dir
	result.EntryCount = bundle.Manifest.EntryCount
	result.Pruned = pruned
	result.LastRunAt = policy.LastRunAt
	return result, nil
}

// pruneAuditExports removes YYYY-MM-DD export folders older than
// retentionDays (0 = keep forever). Only direct children whose names
// parse as dates are touched; anything else is left alone.
func pruneAuditExports(base string, retentionDays int, now time.Time) (int, error) {
	if retentionDays <= 0 {
		return 0, nil
	}
	children, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	cutoff := now.UTC().AddDate(0, 0, -retentionDays)
	names := []string{}
	for _, child := range children {
		if child.IsDir() {
			names = append(names, child.Name())
		}
	}
	sort.Strings(names)
	pruned := 0
	for _, name := range names {
		day, err := time.Parse("2006-01-02", name)
		if err != nil || !day.Before(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(base, name)); err != nil {
			return pruned, err
		}
		pruned++
	}
	return pruned, nil
}
