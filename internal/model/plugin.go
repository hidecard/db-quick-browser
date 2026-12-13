package model

// Plugin DTOs (v0.10 Group C). Plugins are declarative JSON manifests
// only — see internal/plugin and docs/PLUGINS.md. PluginInfo is the
// summary the plugin manager and the export/fake-data/theme pickers
// consume; the full manifest never crosses to the frontend except a
// theme's validated colour tokens (needed to apply the theme).

// PluginInfo describes one installed plugin. Error is set (and the
// other fields best-effort) when the on-disk manifest failed
// validation, so the manager can show the problem instead of hiding
// the plugin. Type is exporter|faker|theme ("" when unknown).
type PluginInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Type        string `json:"type"`
	Author      string `json:"author"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Error       string `json:"error,omitempty"`
	// Exporter summary.
	Format    string `json:"format,omitempty"`    // xml|html|markdown|sql|json
	Extension string `json:"extension,omitempty"` // file extension, no dot
	// Faker summary.
	Locale     string `json:"locale,omitempty"`     // e.g. th-TH
	LocaleName string `json:"localeName,omitempty"` // e.g. Thai (Thailand)
	// Theme summary: Dark picks the base theme the tokens override;
	// Tokens are validated colour values keyed by token name
	// (without the leading --).
	Dark   bool              `json:"dark,omitempty"`
	Tokens map[string]string `json:"tokens,omitempty"`
}

// PluginList is the plugin-manager view: every installed plugin plus
// the plugins folder (next to app.db) for display/open-folder.
type PluginList struct {
	Dir     string       `json:"dir"`
	Plugins []PluginInfo `json:"plugins"`
}
