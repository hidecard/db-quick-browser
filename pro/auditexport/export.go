// Commercial / source-available — see ../LICENSE. Not MIT.
package auditexport

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
)

// Options controls one export bundle.
type Options struct {
	// RedactLiterals replaces SQL string literals with ? in previews.
	// Secret patterns are redacted regardless.
	RedactLiterals bool
	// Edition is the effective edition name recorded in the manifest
	// (e.g. "professional").
	Edition string
	// ExporterVersion is the app/CLI version recorded in the manifest.
	ExporterVersion string
	// GeneratedAt overrides the bundle timestamp (tests); zero = now.
	GeneratedAt time.Time
	// Truncated marks that the source log exceeded the storage cap
	// and only the first entries were exported/verified.
	Truncated bool
}

// File is one file of an export bundle.
type File struct {
	Name    string
	Content []byte
}

// ManifestFile records one payload file's size and SHA-256.
type ManifestFile struct {
	Name   string `json:"name"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Manifest describes an export bundle. ManifestHash is the SHA-256 of
// the canonical JSON encoding of the manifest with ManifestHash
// empty; Files covers the payload files (the manifest cannot hash
// itself, so manifest.json is not listed). Entry hashes in the
// payload refer to the ORIGINAL audit entries: when redaction changed
// a preview, that entry's hash will not recompute from the exported
// text — verify the chain in the app / `dbes audit verify`, and use
// the file hashes + manifest hash to prove the bundle is unaltered
// since export.
type Manifest struct {
	FormatVersion   int            `json:"formatVersion"`
	GeneratedAt     string         `json:"generatedAt"`
	ExporterVersion string         `json:"exporterVersion"`
	Edition         string         `json:"edition"`
	Filter          Filter         `json:"filter"`
	EntryCount      int            `json:"entryCount"`   // entries in this bundle (after filter)
	TotalEntries    int            `json:"totalEntries"` // entries in the log (before filter)
	ChainedEntries  int            `json:"chainedEntries"`
	PreChainEntries int            `json:"preChainEntries"`
	Chain           ChainResult    `json:"chain"`
	SecretsRedacted bool           `json:"secretsRedacted"` // always true
	RedactLiterals  bool           `json:"redactLiterals"`
	Truncated       bool           `json:"truncated,omitempty"`
	Files           []ManifestFile `json:"files"`
	ManifestHash    string         `json:"manifestHash"`
}

// Bundle is a complete compliance export: payload files plus
// manifest.json, ready to write to a directory or hand to a frontend.
type Bundle struct {
	Files    []File
	Manifest Manifest
}

// FileNames of the bundle payloads, in bundle order.
const (
	HTMLFileName     = "audit-report.html"
	CSVFileName      = "audit-entries.csv"
	JSONFileName     = "audit-entries.json"
	ManifestFileName = "manifest.json"
)

// Export builds a compliance bundle from the FULL audit log
// (ascending): the chain is verified over all entries, then the
// filter selects which entries are included. Verifying only the
// filtered subset would be meaningless, so callers must pass the
// whole log (storage.ListAllAuditAscending).
func Export(entries []model.AuditEntry, filter Filter, opts Options) (Bundle, error) {
	filtered, err := ApplyFilter(entries, filter)
	if err != nil {
		return Bundle{}, err
	}
	chain := VerifyChain(entries)
	chain.Truncated = opts.Truncated
	generated := opts.GeneratedAt
	if generated.IsZero() {
		generated = time.Now()
	}
	generated = generated.UTC()

	// Redacted copies for the payload; originals stay untouched.
	exported := make([]model.AuditEntry, len(filtered))
	for i, e := range filtered {
		e.SQLPreview = redactPreview(e.SQLPreview, opts.RedactLiterals)
		exported[i] = e
	}

	manifest := Manifest{
		FormatVersion:   1,
		GeneratedAt:     generated.Format(time.RFC3339),
		ExporterVersion: opts.ExporterVersion,
		Edition:         opts.Edition,
		Filter:          filter,
		EntryCount:      len(exported),
		TotalEntries:    len(entries),
		ChainedEntries:  chain.Chained,
		PreChainEntries: chain.PreChain,
		Chain:           chain,
		SecretsRedacted: true,
		RedactLiterals:  opts.RedactLiterals,
		Truncated:       opts.Truncated,
	}

	html, err := renderHTML(exported, manifest)
	if err != nil {
		return Bundle{}, err
	}
	csvData, err := renderCSV(exported)
	if err != nil {
		return Bundle{}, err
	}
	jsonData, err := renderJSON(exported, manifest)
	if err != nil {
		return Bundle{}, err
	}
	payload := []File{
		{Name: HTMLFileName, Content: html},
		{Name: CSVFileName, Content: csvData},
		{Name: JSONFileName, Content: jsonData},
	}
	for _, f := range payload {
		sum := sha256.Sum256(f.Content)
		manifest.Files = append(manifest.Files, ManifestFile{
			Name: f.Name, Bytes: len(f.Content), SHA256: hex.EncodeToString(sum[:]),
		})
	}
	manifest.ManifestHash, err = manifestHash(manifest)
	if err != nil {
		return Bundle{}, err
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Bundle{}, err
	}
	manifestJSON = append(manifestJSON, '\n')
	return Bundle{
		Files:    append(payload, File{Name: ManifestFileName, Content: manifestJSON}),
		Manifest: manifest,
	}, nil
}

// manifestHash hashes the canonical manifest encoding with the hash
// field empty. Struct field order in encoding/json is deterministic.
func manifestHash(m Manifest) (string, error) {
	m.ManifestHash = ""
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte("dbes-audit-manifest-v1\n"), b...))
	return hex.EncodeToString(sum[:]), nil
}

// VerifyManifestHash recomputes a manifest's hash for comparison.
func VerifyManifestHash(m Manifest) (bool, error) {
	want := m.ManifestHash
	got, err := manifestHash(m)
	if err != nil {
		return false, err
	}
	return want != "" && want == got, nil
}

func renderJSON(entries []model.AuditEntry, m Manifest) ([]byte, error) {
	if entries == nil {
		entries = []model.AuditEntry{}
	}
	doc := struct {
		GeneratedAt string             `json:"generatedAt"`
		Filter      Filter             `json:"filter"`
		Chain       ChainResult        `json:"chain"`
		Entries     []model.AuditEntry `json:"entries"`
	}{m.GeneratedAt, m.Filter, m.Chain, entries}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// csvCell neutralises spreadsheet formula injection: a cell starting
// with =, +, -, @, tab or CR is prefixed with a single quote.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func renderCSV(entries []model.AuditEntry) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{"id", "created_at", "actor", "profile_id", "profile_name",
		"table", "kind", "affected", "sql_preview", "prev_hash", "entry_hash"}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, e := range entries {
		row := []string{
			strconv.FormatInt(e.ID, 10), e.CreatedAt, e.Actor,
			strconv.FormatInt(e.ProfileID, 10), e.ProfileName, e.Table,
			e.Kind, strconv.FormatInt(e.Affected, 10), e.SQLPreview,
			e.PrevHash, e.EntryHash,
		}
		for i := range row {
			row[i] = csvCell(row[i])
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

var htmlTemplate = template.Must(template.New("audit-report").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Audit Export &amp; Compliance Report</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;margin:2rem;color:#1a1a1a;background:#fff}
h1{font-size:1.4rem} table{border-collapse:collapse;width:100%;font-size:.85rem}
th,td{border:1px solid #ccc;padding:.35rem .5rem;text-align:left;vertical-align:top}
th{background:#f0f0f0} code,pre{font-family:ui-monospace,Consolas,monospace;font-size:.8rem}
pre{white-space:pre-wrap;word-break:break-word;margin:0}
.ok{color:#137333;font-weight:600}.bad{color:#b3261e;font-weight:600}
.meta{margin:1rem 0}.meta td{border:none;padding:.15rem .5rem .15rem 0}
.hash{word-break:break-all}
</style>
</head>
<body>
<h1>Audit Export &amp; Compliance Report</h1>
<table class="meta">
<tr><td>Generated</td><td>{{.Manifest.GeneratedAt}}</td></tr>
<tr><td>Exporter</td><td>Database Engineering Studio {{.Manifest.ExporterVersion}} ({{.Manifest.Edition}} edition)</td></tr>
<tr><td>Entries in bundle</td><td>{{.Manifest.EntryCount}} of {{.Manifest.TotalEntries}} in log</td></tr>
<tr><td>Hash chain</td><td>{{if .Manifest.Chain.Valid}}<span class="ok">VALID</span>{{else}}<span class="bad">NOT VALID</span>{{end}} — {{.Manifest.Chain.Message}}</td></tr>
<tr><td>Chained / pre-chain</td><td>{{.Manifest.ChainedEntries}} / {{.Manifest.PreChainEntries}}</td></tr>
<tr><td>Redaction</td><td>secret patterns always{{if .Manifest.RedactLiterals}}; SQL string literals redacted{{end}}</td></tr>
{{if .Manifest.Truncated}}<tr><td>Coverage</td><td><span class="bad">TRUNCATED</span> — log exceeded the export cap; only the first entries are included.</td></tr>{{end}}
</table>
<p>Entry hashes refer to the original audit entries. Where redaction
changed a SQL preview, that entry's hash will not recompute from the
text below; verify the chain in the app (<code>dbes audit verify</code>)
and use <code>manifest.json</code> file hashes to prove this bundle is
unaltered since export.</p>
<table>
<thead><tr><th>ID</th><th>Created (UTC)</th><th>Actor</th><th>Profile</th><th>Table</th><th>Kind</th><th>Affected</th><th>SQL preview</th><th>Entry hash</th></tr></thead>
<tbody>
{{range .Entries}}<tr><td>{{.ID}}</td><td>{{.CreatedAt}}</td><td>{{.Actor}}</td><td>{{.ProfileName}}</td><td>{{.Table}}</td><td>{{.Kind}}</td><td>{{.Affected}}</td><td><pre>{{.SQLPreview}}</pre></td><td class="hash"><code>{{.EntryHash}}</code></td></tr>
{{else}}<tr><td colspan="9">No entries match the export filter.</td></tr>
{{end}}</tbody>
</table>
</body>
</html>
`))

func renderHTML(entries []model.AuditEntry, m Manifest) ([]byte, error) {
	var buf bytes.Buffer
	data := struct {
		Manifest Manifest
		Entries  []model.AuditEntry
	}{m, entries}
	if err := htmlTemplate.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("audit export html: %w", err)
	}
	return buf.Bytes(), nil
}
