// Package plugin implements Database Engineering Studio's declarative plugin
// system (v0.10 Group C).
//
// Security boundary — read this before extending it:
//
//   - A plugin is ONE JSON file, manifest.json. There is no code:
//     no scripts, no binaries, no WASM, no network access, no file
//     access beyond the manifest itself. Nothing in a manifest is
//     ever executed, evaluated as code, or fetched from a URL.
//   - Three types exist, each pure data interpreted by code in this
//     package: exporter (header/row/footer text templates with a
//     fixed placeholder set, values escaped per output format),
//     faker (word lists + a bounded pattern DSL — no regex), and
//     theme (colour values for an allowlist of CSS token names).
//   - Manifests are size-capped, decoded with unknown fields
//     rejected, and fully validated before install and again on
//     every load. A manifest that fails validation is listed with
//     its error and never used.
//   - Installs copy only manifest.json into plugins/<id>/ under the
//     app data dir. Zip entries are checked for path traversal
//     (zip-slip), symlinks, entry count and uncompressed size
//     before anything is written.
//
// See docs/PLUGINS.md for the author-facing format reference.
package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"dbquickbrowser/internal/fakedata"
	"dbquickbrowser/internal/model"
)

// Size caps. A manifest is small data; anything bigger is a mistake
// or an attack, and either way it is refused with a clear error.
const (
	MaxManifestBytes = 256 * 1024 // one manifest.json
	MaxTemplateBytes = 32 * 1024  // each exporter template
	MaxZipBytes      = 1024 * 1024
	MaxZipEntries    = 16
	MaxListEntries   = 500 // each faker word list
	MaxListEntryLen  = 100 // runes, each faker word-list entry
	MaxPlugins       = 200 // installed plugin folders scanned
)

// Types.
const (
	TypeExporter = "exporter"
	TypeFaker    = "faker"
	TypeTheme    = "theme"
)

// Manifest is the on-disk plugin format. Exactly one of
// Exporter/Faker/Theme must be present and match Type.
type Manifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Type        string `json:"type"`
	Author      string `json:"author"`
	Description string `json:"description,omitempty"`

	Exporter *ExporterSpec `json:"exporter,omitempty"`
	Faker    *FakerSpec    `json:"faker,omitempty"`
	Theme    *ThemeSpec    `json:"theme,omitempty"`
}

// ExporterSpec is a template exporter. Format picks the escaping
// applied to substituted values; Extension is the output file
// extension (no dot). Templates use the placeholder set documented
// in template.go; Row is required, Header/Footer may be empty.
type ExporterSpec struct {
	Format    string `json:"format"`    // xml|html|markdown|sql|json
	Extension string `json:"extension"` // e.g. xml, md, html
	Header    string `json:"header,omitempty"`
	Row       string `json:"row"`
	Footer    string `json:"footer,omitempty"`
	// RowSeparator is literal text written between rows (never
	// before the first or after the last), e.g. ",\n" for a JSON
	// array variant. No placeholders.
	RowSeparator string `json:"rowSeparator,omitempty"`
}

// FakerSpec is one fake-data locale. GivenNames and Cities are
// required; the rest fall back to the built-in Myanmar lists.
// Patterns use the fakedata pattern DSL (# digit, @ letter,
// {given}/{family}/{city}/{company}/{word}/{number}) — no regex.
type FakerSpec struct {
	Locale         string   `json:"locale"` // e.g. th-TH
	LocaleName     string   `json:"localeName,omitempty"`
	GivenNames     []string `json:"givenNames"`
	FamilyNames    []string `json:"familyNames,omitempty"`
	Cities         []string `json:"cities"`
	CompanyWords   []string `json:"companyWords,omitempty"`
	CompanyKinds   []string `json:"companyKinds,omitempty"`
	Words          []string `json:"words,omitempty"`
	PhonePattern   string   `json:"phonePattern,omitempty"`
	AddressPattern string   `json:"addressPattern,omitempty"`
	NamePattern    string   `json:"namePattern,omitempty"`
}

// ThemeSpec overrides colour tokens on top of the built-in dark
// (Dark=true) or light base theme. Token keys are CSS custom
// property names without the leading "--" and must be in
// ThemeTokens; values must be plain colours (see validColor).
type ThemeSpec struct {
	Dark   bool              `json:"dark"`
	Tokens map[string]string `json:"tokens"`
}

// ThemeTokens is the allowlist of colour tokens a theme plugin may
// set — every colour custom property in frontend/src/styles.css.
// Layout tokens (--radius, --space-*) and composite values
// (--focus-ring) are deliberately not themeable.
var ThemeTokens = map[string]bool{
	"bg": true, "bg-deep": true, "surface": true, "surface-2": true,
	"hover": true, "border": true, "border-soft": true,
	"text": true, "text-2": true, "text-3": true,
	"muted": true, "muted-2": true,
	"accent": true, "accent-bright": true,
	"accent-soft-bg": true, "accent-soft-text": true,
	"on-accent-soft": true, "driver-bg": true,
	"ok": true, "ok-bg": true, "ok-text": true,
	"warn": true, "warn-bg": true, "warn-deep": true, "warn-text": true,
	"danger-solid": true, "danger": true, "danger-bg": true,
	"danger-bright": true, "danger-deep": true,
	"danger-soft": true, "danger-text": true,
	"pk": true, "fk": true, "fk-bright": true,
	"null": true, "blob": true,
	"row-hover": true, "change-bg": true, "shadow": true,
	"editor-bg": true, "editor-active": true, "editor-selection": true,
	"cm-keyword": true, "cm-number": true, "cm-operator": true,
	"cm-string": true, "cm-type": true,
}

var (
	idRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)
	versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
	localeRe  = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)
	extRe     = regexp.MustCompile(`^[a-z0-9]{1,10}$`)
	hexRe     = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	rgbRe     = regexp.MustCompile(`^rgba?\(\s*\d{1,3}\s*,\s*\d{1,3}\s*,\s*\d{1,3}\s*(,\s*(0|1|0?\.\d+)\s*)?\)$`)
)

// validColor accepts only #rgb/#rgba/#rrggbb/#rrggbbaa and
// rgb()/rgba() with numeric components. No url(), no var(), no
// expressions, no semicolons — a theme value can never break out of
// its custom property.
func validColor(v string) bool {
	if hexRe.MatchString(v) {
		return true
	}
	if !rgbRe.MatchString(v) {
		return false
	}
	// Components must be <= 255 (the regex only bounds digits).
	inner := v[strings.IndexByte(v, '(')+1 : len(v)-1]
	parts := strings.Split(inner, ",")
	for i := 0; i < 3 && i < len(parts); i++ {
		n := 0
		for _, r := range strings.TrimSpace(parts[i]) {
			n = n*10 + int(r-'0')
		}
		if n > 255 {
			return false
		}
	}
	return true
}

func invalid(format string, args ...any) error {
	return model.NewError("invalid_plugin", fmt.Sprintf(format, args...), "", false)
}

func checkText(field, value string, maxRunes int, required bool) error {
	trimmed := strings.TrimSpace(value)
	if required && trimmed == "" {
		return invalid("Plugin manifest is missing required field %q", field)
	}
	if utf8.RuneCountInString(value) > maxRunes {
		return invalid("Plugin field %q is longer than %d characters", field, maxRunes)
	}
	for _, r := range value {
		if r < 0x20 && r != '\n' && r != '\t' {
			return invalid("Plugin field %q contains a control character", field)
		}
	}
	return nil
}

// ParseManifest decodes and validates one manifest.json. Unknown
// fields are rejected so a manifest written for a newer format
// fails loudly instead of being silently half-applied.
func ParseManifest(data []byte) (Manifest, error) {
	if len(data) == 0 {
		return Manifest{}, invalid("Plugin manifest is empty")
	}
	if len(data) > MaxManifestBytes {
		return Manifest{}, invalid(
			"Plugin manifest is %d bytes; the limit is %d", len(data), MaxManifestBytes)
	}
	if !utf8.Valid(data) {
		return Manifest{}, invalid("Plugin manifest is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, invalid("Plugin manifest is not valid JSON: %v", err)
	}
	if dec.More() {
		return Manifest{}, invalid("Plugin manifest has trailing data after the JSON object")
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Validate checks the whole manifest schema.
func (m Manifest) Validate() error {
	if !idRe.MatchString(m.ID) {
		return invalid("Plugin id %q is invalid (lowercase letters, digits and hyphens, 2-64 chars, starting with a letter or digit)", m.ID)
	}
	if err := checkText("name", m.Name, 80, true); err != nil {
		return err
	}
	if err := checkText("author", m.Author, 80, true); err != nil {
		return err
	}
	if err := checkText("description", m.Description, 500, false); err != nil {
		return err
	}
	if !versionRe.MatchString(m.Version) {
		return invalid("Plugin version %q is invalid (expected e.g. 1.0.0)", m.Version)
	}
	present := 0
	for _, p := range []bool{m.Exporter != nil, m.Faker != nil, m.Theme != nil} {
		if p {
			present++
		}
	}
	if present != 1 {
		return invalid("Plugin manifest must contain exactly one of \"exporter\", \"faker\" or \"theme\"")
	}
	switch m.Type {
	case TypeExporter:
		if m.Exporter == nil {
			return invalid("Plugin type is \"exporter\" but the \"exporter\" object is missing")
		}
		return m.Exporter.validate()
	case TypeFaker:
		if m.Faker == nil {
			return invalid("Plugin type is \"faker\" but the \"faker\" object is missing")
		}
		return m.Faker.validate()
	case TypeTheme:
		if m.Theme == nil {
			return invalid("Plugin type is \"theme\" but the \"theme\" object is missing")
		}
		return m.Theme.validate()
	default:
		return invalid("Plugin type %q is unknown (expected exporter, faker or theme)", m.Type)
	}
}

func (e *ExporterSpec) validate() error {
	switch e.Format {
	case "xml", "html", "markdown", "sql", "json":
	default:
		return invalid("Exporter format %q is unknown (expected xml, html, markdown, sql or json)", e.Format)
	}
	if !extRe.MatchString(e.Extension) {
		return invalid("Exporter extension %q is invalid (1-10 lowercase letters/digits, no dot)", e.Extension)
	}
	if strings.TrimSpace(e.Row) == "" {
		return invalid("Exporter row template is required")
	}
	if len(e.RowSeparator) > 100 || strings.Contains(e.RowSeparator, "{{") {
		return invalid("Exporter rowSeparator must be literal text of at most 100 bytes (no placeholders)")
	}
	for name, tpl := range map[string]string{
		"header": e.Header, "row": e.Row, "footer": e.Footer,
	} {
		if len(tpl) > MaxTemplateBytes {
			return invalid("Exporter %s template is %d bytes; the limit is %d", name, len(tpl), MaxTemplateBytes)
		}
		if _, err := parseTemplate(tpl); err != nil {
			return invalid("Exporter %s template: %v", name, err)
		}
	}
	return nil
}

func (f *FakerSpec) validate() error {
	if !localeRe.MatchString(f.Locale) {
		return invalid("Faker locale %q is invalid (expected e.g. th-TH)", f.Locale)
	}
	if err := checkText("localeName", f.LocaleName, 80, false); err != nil {
		return err
	}
	lists := map[string][]string{
		"givenNames": f.GivenNames, "familyNames": f.FamilyNames,
		"cities": f.Cities, "companyWords": f.CompanyWords,
		"companyKinds": f.CompanyKinds, "words": f.Words,
	}
	for name, list := range lists {
		if len(list) > MaxListEntries {
			return invalid("Faker list %q has %d entries; the limit is %d", name, len(list), MaxListEntries)
		}
		for _, entry := range list {
			if strings.TrimSpace(entry) == "" {
				return invalid("Faker list %q contains an empty entry", name)
			}
			if err := checkText(name, entry, MaxListEntryLen, true); err != nil {
				return err
			}
		}
	}
	if len(f.GivenNames) == 0 {
		return invalid("Faker plugin needs a non-empty \"givenNames\" list")
	}
	if len(f.Cities) == 0 {
		return invalid("Faker plugin needs a non-empty \"cities\" list")
	}
	for name, pattern := range map[string]string{
		"phonePattern": f.PhonePattern, "addressPattern": f.AddressPattern,
		"namePattern": f.NamePattern,
	} {
		if err := fakedata.ValidatePattern(pattern); err != nil {
			return invalid("Faker %s: %v", name, err)
		}
	}
	return nil
}

func (t *ThemeSpec) validate() error {
	if len(t.Tokens) == 0 {
		return invalid("Theme plugin needs at least one colour token")
	}
	if len(t.Tokens) > len(ThemeTokens) {
		return invalid("Theme plugin sets %d tokens; only %d are known", len(t.Tokens), len(ThemeTokens))
	}
	for key, value := range t.Tokens {
		if !ThemeTokens[key] {
			return invalid("Theme token %q is not a known colour token", key)
		}
		if !validColor(strings.TrimSpace(value)) {
			return invalid("Theme token %q value %q is not a plain colour (#rrggbb or rgba(...))", key, value)
		}
	}
	return nil
}

// LocaleData converts a faker manifest to the generator's shape.
func (m Manifest) LocaleData() *fakedata.LocaleData {
	if m.Faker == nil {
		return nil
	}
	f := m.Faker
	return &fakedata.LocaleData{
		Locale: f.Locale, Name: f.LocaleName,
		GivenNames: f.GivenNames, FamilyNames: f.FamilyNames,
		Cities: f.Cities, CompanyWords: f.CompanyWords,
		CompanyKinds: f.CompanyKinds, Words: f.Words,
		PhonePattern: f.PhonePattern, AddressPattern: f.AddressPattern,
		NamePattern: f.NamePattern,
	}
}

// Info builds the frontend summary for a valid manifest.
func (m Manifest) Info(enabled bool) model.PluginInfo {
	info := model.PluginInfo{
		ID: m.ID, Name: m.Name, Version: m.Version, Type: m.Type,
		Author: m.Author, Description: m.Description, Enabled: enabled,
	}
	switch {
	case m.Exporter != nil:
		info.Format = m.Exporter.Format
		info.Extension = m.Exporter.Extension
	case m.Faker != nil:
		info.Locale = m.Faker.Locale
		info.LocaleName = m.Faker.LocaleName
	case m.Theme != nil:
		info.Dark = m.Theme.Dark
		info.Tokens = m.Theme.Tokens
	}
	return info
}
