package model

// Audit Export & Compliance DTOs (Professional feature "audit-export",
// implemented by the source-available pro/auditexport module). The DTOs
// live in model so the Wails binding contract stays in one place; the
// export/verify logic itself is Professional code. The underlying
// audit log and its hash chain are Community/MIT and always readable
// via ListAudit — only compliance export and chain verification are
// gated.

// AuditExportFilter narrows an audit export/preview. Empty fields
// match everything. From/To accept RFC3339 timestamps or YYYY-MM-DD
// dates (UTC; a date-only To covers the whole day). ProfileName,
// Actor and Kind match exactly, case-insensitively.
type AuditExportFilter struct {
	From        string `json:"from,omitempty"`
	To          string `json:"to,omitempty"`
	ProfileName string `json:"profileName,omitempty"`
	Actor       string `json:"actor,omitempty"`
	Kind        string `json:"kind,omitempty"`
}

// AuditChainVerification is the result of verifying the audit hash
// chain over the full log (ascending). PreChain entries predate the
// v17 hash chain and cannot be verified; Valid is true only when at
// least one chained entry exists and every chained entry links and
// recomputes correctly (an empty log is valid). BrokenEntryID is the
// first entry that failed, 0 when none did (including the
// all-pre-chain "nothing verifiable yet" case).
type AuditChainVerification struct {
	Total         int    `json:"total"`
	Chained       int    `json:"chained"`
	PreChain      int    `json:"preChain"`
	Valid         bool   `json:"valid"`
	BrokenEntryID int64  `json:"brokenEntryId,omitempty"`
	Message       string `json:"message"`
	Truncated     bool   `json:"truncated,omitempty"` // log exceeded the export cap; only the first entries were checked
}

// AuditExportStatus is the Audit Export page state. Counts and chain
// state are shown without a licence (upsell-safe); export and verify
// actions require the Professional entitlement.
type AuditExportStatus struct {
	Entitled        bool   `json:"entitled"`
	Edition         string `json:"edition"`
	TotalEntries    int    `json:"totalEntries"`
	ChainedEntries  int    `json:"chainedEntries"`
	PreChainEntries int    `json:"preChainEntries"`
	ChainValid      bool   `json:"chainValid"`
	ChainMessage    string `json:"chainMessage"`
	Truncated       bool   `json:"truncated,omitempty"`
}

// AuditExportPreview is the pre-export count summary for a filter.
// Allowed without a licence; it reveals counts only, never entries.
type AuditExportPreview struct {
	Entitled        bool `json:"entitled"`
	TotalEntries    int  `json:"totalEntries"`
	MatchingEntries int  `json:"matchingEntries"`
	ChainedEntries  int  `json:"chainedEntries"`  // among matching
	PreChainEntries int  `json:"preChainEntries"` // among matching
	Truncated       bool `json:"truncated,omitempty"`
}

// AuditExportFile is one file of an export bundle, returned to the
// frontend for download (content is text: HTML/CSV/JSON).
type AuditExportFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// AuditExportResult is a completed compliance export bundle.
type AuditExportResult struct {
	Files        []AuditExportFile `json:"files"`
	EntryCount   int               `json:"entryCount"`
	ManifestHash string            `json:"manifestHash"`
	ChainValid   bool              `json:"chainValid"`
	ChainMessage string            `json:"chainMessage"`
}

// AuditExportPolicy is the scheduled-export policy, persisted in app
// settings. RetentionDays 0 keeps scheduled exports forever. The
// schedule only runs while the app is open (checked on launch) and
// only with a Professional licence.
type AuditExportPolicy struct {
	Enabled        bool   `json:"enabled"`
	Frequency      string `json:"frequency"` // daily | weekly
	RetentionDays  int    `json:"retentionDays"`
	RedactLiterals bool   `json:"redactLiterals"`
	LastRunAt      string `json:"lastRunAt,omitempty"` // RFC3339, set by the runner
}

// DefaultAuditExportPolicy returns the policy for a fresh install:
// disabled, daily, keep 365 days, literals redacted.
func DefaultAuditExportPolicy() AuditExportPolicy {
	return AuditExportPolicy{Frequency: "daily", RetentionDays: 365, RedactLiterals: true}
}

// AuditExportRunResult reports one RunDueAuditExport check. Ran is
// false (with Reason) when the policy is disabled, not due, or the
// Professional licence is missing — none of those is an error.
type AuditExportRunResult struct {
	Ran        bool   `json:"ran"`
	Reason     string `json:"reason,omitempty"`
	Directory  string `json:"directory,omitempty"`
	EntryCount int    `json:"entryCount,omitempty"`
	Pruned     int    `json:"pruned,omitempty"` // expired export folders removed
	LastRunAt  string `json:"lastRunAt,omitempty"`
}
