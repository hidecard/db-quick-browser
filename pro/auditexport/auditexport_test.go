// Commercial / source-available — see ../LICENSE. Not MIT.
package auditexport

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/edition"
	"dbquickbrowser/internal/model"
)

// chained builds n properly hash-chained entries (ids 1..n), as
// storage.AddAudit would write them.
func chained(n int) []model.AuditEntry {
	entries := []model.AuditEntry{}
	prev := ""
	for i := 1; i <= n; i++ {
		e := model.AuditEntry{
			ID: int64(i), ProfileID: 1, ProfileName: "shop", Table: "users",
			Kind: "update", Affected: 1, Actor: "smith",
			SQLPreview: "UPDATE users SET name = ?",
			CreatedAt:  "2026-12-17T10:00:00Z", PrevHash: prev,
		}
		e.EntryHash = model.AuditEntryHash(e)
		prev = e.EntryHash
		entries = append(entries, e)
	}
	return entries
}

func preChain(n int, startID int64) []model.AuditEntry {
	entries := []model.AuditEntry{}
	for i := int64(0); i < int64(n); i++ {
		entries = append(entries, model.AuditEntry{
			ID: startID + i, ProfileName: "shop", Table: "users", Kind: "delete",
			Affected: 2, SQLPreview: "DELETE ...", CreatedAt: "2026-12-01T09:00:00Z",
		})
	}
	return entries
}

func TestModuleRegistrationAndEntitlement(t *testing.T) {
	r := edition.NewRegistry()
	if err := RegisterInto(r); err != nil {
		t.Fatal(err)
	}
	if r.CanUse(FeatureID) {
		t.Fatal("module alone must not entitle audit-export")
	}
	r.SetEntitlement(edition.Professional, []string{FeatureID}, true)
	if !r.CanUse(FeatureID) {
		t.Fatal("module + licence must entitle audit-export")
	}
	m := Module{}
	if m.ID() != "audit-export-module" || len(m.Features()) != 1 ||
		m.Features()[0].ID != FeatureID ||
		m.Features()[0].Edition != edition.Professional ||
		m.Features()[0].Since != "post-v1.0.0" {
		t.Fatalf("module = %+v features=%+v", m.ID(), m.Features())
	}
	// Register() into Default is idempotent (no panic on repeat).
	Register()
	Register()
}

func TestVerifyChainValid(t *testing.T) {
	res := VerifyChain(chained(3))
	if !res.Valid || res.Total != 3 || res.Chained != 3 || res.PreChain != 0 || res.BrokenEntryID != 0 {
		t.Fatalf("valid chain = %+v", res)
	}
	if res := VerifyChain(nil); !res.Valid || res.Total != 0 {
		t.Fatalf("empty log = %+v", res)
	}
}

func TestVerifyChainPreChainHonesty(t *testing.T) {
	// Pre-chain entries, then a chain starting after them (ids shift).
	entries := preChain(2, 1)
	tail := chained(2)
	for i := range tail {
		tail[i].ID += 2
		if i == 0 {
			tail[i].PrevHash = ""
		} else {
			tail[i].PrevHash = tail[i-1].EntryHash
		}
		tail[i].EntryHash = model.AuditEntryHash(tail[i])
	}
	entries = append(entries, tail...)
	res := VerifyChain(entries)
	if !res.Valid || res.PreChain != 2 || res.Chained != 2 {
		t.Fatalf("mixed chain = %+v", res)
	}
	if !strings.Contains(res.Message, "cannot be verified") {
		t.Fatalf("message must be honest about pre-chain: %q", res.Message)
	}
	// All pre-chain: not valid, but nothing proven broken.
	res = VerifyChain(preChain(3, 1))
	if res.Valid || res.BrokenEntryID != 0 || res.PreChain != 3 || res.Chained != 0 {
		t.Fatalf("all pre-chain = %+v", res)
	}
}

func TestVerifyChainTamperAndGaps(t *testing.T) {
	// Field tamper: hash no longer recomputes.
	entries := chained(3)
	entries[1].Affected = 999
	if res := VerifyChain(entries); res.Valid || res.BrokenEntryID != 2 {
		t.Fatalf("tampered field = %+v", res)
	}
	// Deletion: entry 3 no longer links to entry 1.
	entries = chained(3)
	entries = []model.AuditEntry{entries[0], entries[2]}
	if res := VerifyChain(entries); res.Valid || res.BrokenEntryID != 3 {
		t.Fatalf("deleted middle = %+v", res)
	}
	// Stripped hash after chain start.
	entries = chained(3)
	entries[2].EntryHash = ""
	if res := VerifyChain(entries); res.Valid || res.BrokenEntryID != 3 {
		t.Fatalf("stripped hash = %+v", res)
	}
	// First chained entry pointing at a missing predecessor.
	entries = chained(3)[1:]
	if res := VerifyChain(entries); res.Valid || res.BrokenEntryID != 2 {
		t.Fatalf("missing predecessor = %+v", res)
	}
	// Actor tamper is covered by the hash too.
	entries = chained(2)
	entries[0].Actor = "mallory"
	if res := VerifyChain(entries); res.Valid || res.BrokenEntryID != 1 {
		t.Fatalf("actor tamper = %+v", res)
	}
}

func TestApplyFilter(t *testing.T) {
	entries := chained(3)
	entries[0].CreatedAt = "2026-12-15T23:59:59Z"
	entries[1].CreatedAt = "2026-12-16T12:00:00Z"
	entries[1].Actor = "Aye"
	entries[1].Kind = "delete"
	entries[2].CreatedAt = "2026-12-17T00:00:01Z"
	entries[2].ProfileName = "prod"

	cases := []struct {
		filter Filter
		want   int
	}{
		{Filter{}, 3},
		{Filter{From: "2026-12-16"}, 2},
		{Filter{To: "2026-12-16"}, 2}, // whole day included
		{Filter{From: "2026-12-16", To: "2026-12-16"}, 1},
		{Filter{From: "2026-12-16T12:00:00Z"}, 2},
		{Filter{To: "2026-12-16T12:00:00Z"}, 2}, // inclusive
		{Filter{Actor: "aye"}, 1},               // case-insensitive
		{Filter{Kind: "DELETE"}, 1},
		{Filter{ProfileName: "prod"}, 1},
		{Filter{ProfileName: "nope"}, 0},
	}
	for _, c := range cases {
		got, err := ApplyFilter(entries, c.filter)
		if err != nil || len(got) != c.want {
			t.Errorf("filter %+v = %d entries err=%v, want %d", c.filter, len(got), err, c.want)
		}
	}
	if _, err := ApplyFilter(entries, Filter{From: "yesterday"}); err == nil {
		t.Fatal("bad date accepted")
	}
	if err := ValidateFilter(Filter{From: "2026-12-17", To: "2026-12-16"}); err == nil {
		t.Fatal("from after to accepted")
	}
}

func TestExportBundleFormatsManifestRedaction(t *testing.T) {
	entries := chained(2)
	entries[0].SQLPreview = "UPDATE users SET password = 'hunter2', name = 'Aye Chan' -- token=abc123secret"
	entries[1].SQLPreview = "SELECT * FROM t WHERE note = '<script>alert(1)</script>'"
	// Re-chain after editing previews so the chain stays valid.
	prev := ""
	for i := range entries {
		entries[i].PrevHash = prev
		entries[i].EntryHash = model.AuditEntryHash(entries[i])
		prev = entries[i].EntryHash
	}
	generated := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	bundle, err := Export(entries, Filter{}, Options{
		Edition: "professional", ExporterVersion: "1.0.0", GeneratedAt: generated,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Files) != 4 {
		t.Fatalf("files = %d", len(bundle.Files))
	}
	byName := map[string]string{}
	for _, f := range bundle.Files {
		byName[f.Name] = string(f.Content)
	}
	for _, name := range []string{HTMLFileName, CSVFileName, JSONFileName, ManifestFileName} {
		if byName[name] == "" {
			t.Fatalf("missing %s", name)
		}
	}
	// Secrets always redacted, in every format; literals kept by default.
	for name, content := range byName {
		if strings.Contains(content, "hunter2") || strings.Contains(content, "abc123secret") {
			t.Errorf("%s leaked a secret:\n%s", name, content)
		}
	}
	if !strings.Contains(byName[CSVFileName], "Aye Chan") {
		t.Error("literal redacted without the option")
	}
	// HTML escaping: the script tag must not survive raw.
	if strings.Contains(byName[HTMLFileName], "<script>alert(1)</script>") ||
		!strings.Contains(byName[HTMLFileName], "&lt;script&gt;") {
		t.Error("HTML report does not escape entry content")
	}
	// Manifest: counts, chain, file hashes, manifest hash verifies.
	m := bundle.Manifest
	if m.EntryCount != 2 || m.TotalEntries != 2 || !m.Chain.Valid ||
		!m.SecretsRedacted || m.RedactLiterals || m.Edition != "professional" ||
		m.GeneratedAt != "2026-12-17T12:00:00Z" || len(m.Files) != 3 {
		t.Fatalf("manifest = %+v", m)
	}
	ok, err := VerifyManifestHash(m)
	if err != nil || !ok {
		t.Fatalf("manifest hash verify ok=%v err=%v", ok, err)
	}
	var decoded Manifest
	if err := json.Unmarshal([]byte(byName[ManifestFileName]), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ManifestHash != m.ManifestHash {
		t.Fatal("manifest.json hash mismatch")
	}
	// Tampering with the manifest breaks its hash.
	decoded.EntryCount = 999
	if ok, _ := VerifyManifestHash(decoded); ok {
		t.Fatal("tampered manifest still verifies")
	}
	// JSON payload parses and carries redacted entries.
	var doc struct {
		Entries []model.AuditEntry `json:"entries"`
	}
	if err := json.Unmarshal([]byte(byName[JSONFileName]), &doc); err != nil || len(doc.Entries) != 2 {
		t.Fatalf("json payload err=%v entries=%d", err, len(doc.Entries))
	}
	// Originals untouched by redaction.
	if !strings.Contains(entries[0].SQLPreview, "hunter2") {
		t.Fatal("Export mutated the caller's entries")
	}
}

func TestExportRedactLiteralsAndFilter(t *testing.T) {
	entries := chained(3)
	entries[0].SQLPreview = "INSERT INTO users VALUES ('Aye', 'it''s fine')"
	entries[1].Kind = "delete"
	prev := ""
	for i := range entries {
		entries[i].PrevHash = prev
		entries[i].EntryHash = model.AuditEntryHash(entries[i])
		prev = entries[i].EntryHash
	}
	bundle, err := Export(entries, Filter{Kind: "update"}, Options{RedactLiterals: true})
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Manifest.EntryCount != 2 || bundle.Manifest.TotalEntries != 3 {
		t.Fatalf("counts = %+v", bundle.Manifest)
	}
	if !bundle.Manifest.Chain.Valid {
		t.Fatal("chain must verify over the full log, not the filtered subset")
	}
	for _, f := range bundle.Files {
		if strings.Contains(string(f.Content), "Aye") || strings.Contains(string(f.Content), "fine") {
			t.Errorf("%s kept a SQL literal with redact-literals on", f.Name)
		}
	}
	if _, err := Export(entries, Filter{From: "bogus"}, Options{}); err == nil {
		t.Fatal("bad filter accepted by Export")
	}
}

func TestRedactionPatterns(t *testing.T) {
	cases := []struct{ in, mustNotContain, mustContain string }{
		{"password='hunter2'", "hunter2", "password=***"},
		{`SET passwd = "s3cret"`, "s3cret", "***"},
		{"api_key: AKIA123456", "AKIA123456", "***"},
		{"Authorization: Bearer abcdef1234567890", "abcdef1234567890", "Bearer ***"},
		{"postgres://app:p4ss@db.example.com/shop", "p4ss", "app:***@"},
		{`{"client_secret": "shhh-value"}`, "shhh-value", "***"},
		{"UPDATE users SET name = 'Aye'", "password", "Aye"}, // untouched
	}
	for _, c := range cases {
		got := RedactSecrets(c.in)
		if strings.Contains(got, c.mustNotContain) && c.mustNotContain != "password" {
			t.Errorf("RedactSecrets(%q) = %q, still contains %q", c.in, got, c.mustNotContain)
		}
		if !strings.Contains(got, c.mustContain) {
			t.Errorf("RedactSecrets(%q) = %q, want containing %q", c.in, got, c.mustContain)
		}
	}
	if got := RedactSQLLiterals("WHERE a='x' AND b='it''s' AND c=\"ident\""); got != `WHERE a=? AND b=? AND c="ident"` {
		t.Errorf("literals = %q", got)
	}
	// CSV formula injection neutralised.
	if got := csvCell("=2+5"); got != "'=2+5" {
		t.Errorf("csvCell = %q", got)
	}
	if got := csvCell("normal"); got != "normal" {
		t.Errorf("csvCell = %q", got)
	}
}
