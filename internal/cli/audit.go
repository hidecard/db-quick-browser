package cli

// Audit Export & Compliance CLI (Professional, pro/auditexport):
// `dbes audit export|verify`. Both verbs require a Professional
// licence entitling "audit-export" (license.json next to app.db, or
// $DBES_LICENSE_FILE); without one they refuse with exit 3 and never
// touch the log. The audit log itself remains Community-readable in
// the desktop app. Export is non-interactive: --out DIR is required.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dbquickbrowser/internal/edition"
	"dbquickbrowser/internal/license"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/version"
	"dbquickbrowser/pro/auditexport"
)

// Test hooks: licence public key / file injection. Production uses
// the embedded key and license.json next to app.db.
var (
	auditPublicKey   = license.EmbeddedPublicKey
	auditLicensePath string // overrides license.json location when set
)

// auditEntitlement verifies the stored licence and reports whether
// audit-export is usable (module registered + licence entitlement),
// plus a human reason when it is not.
func (e *env) auditEntitlement() (editionName string, entitled bool, reason string) {
	auditexport.Register()
	if err := e.openStore(); err != nil {
		return edition.Community, false, err.Error()
	}
	path := auditLicensePath
	if path == "" {
		path = os.Getenv("DBES_LICENSE_FILE")
	}
	if path == "" {
		path = filepath.Join(filepath.Dir(e.store.Path()), "license.json")
	}
	pub, _ := auditPublicKey()
	data, err := os.ReadFile(path) // #nosec G304,G703 -- operator-named licence file / fixed path next to app.db
	if err != nil {
		edition.Default.SetEntitlement("", nil, false)
		return edition.Community, false,
			"no Professional licence found (expected license.json next to app.db)"
	}
	res := license.Verify(pub, data, time.Now())
	if !res.Valid {
		edition.Default.SetEntitlement("", nil, false)
		return edition.Community, false, res.Reason
	}
	edition.Default.SetEntitlement(res.Payload.Edition, res.Payload.Features, true)
	if !edition.Default.CanUse(auditexport.FeatureID) {
		return res.Payload.Edition, false,
			"licence does not entitle the audit-export feature"
	}
	return res.Payload.Edition, true, ""
}

func (e *env) auditGate(jsonOut bool) (string, bool) {
	editionName, entitled, reason := e.auditEntitlement()
	if entitled {
		return editionName, true
	}
	msg := fmt.Sprintf(
		"Audit Export & Compliance is a Professional feature: %s. "+
			"Import a Professional licence in Settings > Edition (the audit log itself stays readable without one).",
		reason)
	if jsonOut {
		_ = writeJSON(e.stdout, map[string]any{
			"ok": false, "code": "professional_required", "error": msg,
		})
	} else {
		fmt.Fprintf(e.stderr, "error: %s\n", msg)
	}
	return editionName, false
}

func (e *env) cmdAudit(args []string) int {
	usage := e.usage("audit")
	if len(args) == 0 {
		return e.fail(usageErr("expected `%s audit export|verify`\n%s", e.prog, usage))
	}
	switch args[0] {
	case "export":
		return e.cmdAuditExport(args[1:])
	case "verify":
		return e.cmdAuditVerify(args[1:])
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr("unknown audit subcommand %q\n%s", args[0], usage))
	}
}

func (e *env) cmdAuditExport(args []string) int {
	usage := e.usage("audit")
	cf := e.newFlags("audit export")
	from := cf.fs.String("from", "", "include entries from RFC3339 timestamp or YYYY-MM-DD")
	to := cf.fs.String("to", "", "include entries up to RFC3339 timestamp or YYYY-MM-DD")
	profile := cf.fs.String("profile", "", "only this profile name")
	actor := cf.fs.String("actor", "", "only this actor (OS username)")
	kind := cf.fs.String("kind", "", "only this kind (update|insert|delete|mixed|...)")
	out := cf.fs.String("out", "", "output directory for the export bundle (required)")
	redact := cf.fs.Bool("redact-literals", false, "redact SQL string literals (secrets are always redacted)")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if strings.TrimSpace(*out) == "" {
		return e.fail(usageErr("--out DIR is required (non-interactive export)\n%s", usage))
	}
	filter := model.AuditExportFilter{
		From: *from, To: *to, ProfileName: *profile, Actor: *actor, Kind: *kind,
	}
	if err := auditexport.ValidateFilter(filter); err != nil {
		return e.fail(usageErr("%s\n%s", err, usage))
	}
	editionName, ok := e.auditGate(*jsonOut)
	if !ok {
		return exitGuard
	}
	entries, truncated, err := e.store.ListAllAuditAscending()
	if err != nil {
		return e.fail(err)
	}
	bundle, err := auditexport.Export(entries, filter, auditexport.Options{
		RedactLiterals:  *redact,
		Edition:         editionName,
		ExporterVersion: version.Current,
		Truncated:       truncated,
	})
	if err != nil {
		return e.fail(err)
	}
	if err := os.MkdirAll(*out, 0o750); err != nil {
		return e.fail(err)
	}
	files := []string{}
	for _, f := range bundle.Files {
		// Bundle file names are fixed constants, never user input;
		// --out is explicitly named by the operator running the CLI.
		path := filepath.Join(*out, f.Name)
		if err := os.WriteFile(path, f.Content, 0o600); err != nil { // #nosec G703 -- operator-named output dir, fixed bundle names
			return e.fail(err)
		}
		files = append(files, path)
	}
	if *jsonOut {
		return e.jsonResult(map[string]any{
			"ok": true, "out": *out, "files": files,
			"entryCount":   bundle.Manifest.EntryCount,
			"totalEntries": bundle.Manifest.TotalEntries,
			"manifestHash": bundle.Manifest.ManifestHash,
			"chainValid":   bundle.Manifest.Chain.Valid,
			"chainMessage": bundle.Manifest.Chain.Message,
			"truncated":    truncated,
		})
	}
	fmt.Fprintf(e.stdout, "Exported %d of %d audit entries to %s\n",
		bundle.Manifest.EntryCount, bundle.Manifest.TotalEntries, *out)
	for _, path := range files {
		fmt.Fprintf(e.stdout, "  %s\n", path)
	}
	fmt.Fprintf(e.stdout, "Chain: %s\nManifest SHA-256: %s\n",
		bundle.Manifest.Chain.Message, bundle.Manifest.ManifestHash)
	return exitOK
}

func (e *env) cmdAuditVerify(args []string) int {
	usage := e.usage("audit")
	cf := e.newFlags("audit verify")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if _, ok := e.auditGate(*jsonOut); !ok {
		return exitGuard
	}
	entries, truncated, err := e.store.ListAllAuditAscending()
	if err != nil {
		return e.fail(err)
	}
	chain := auditexport.VerifyChain(entries)
	chain.Truncated = truncated
	if truncated {
		chain.Message += " Note: the log exceeded the export cap; only the first entries were checked."
	}
	if *jsonOut {
		if err := writeJSON(e.stdout, map[string]any{
			"ok": chain.Valid, "chain": chain,
		}); err != nil {
			return e.fail(err)
		}
	} else {
		fmt.Fprintf(e.stdout, "Audit entries: %d (chained %d, pre-chain %d)\n",
			chain.Total, chain.Chained, chain.PreChain)
		fmt.Fprintf(e.stdout, "%s\n", chain.Message)
		if chain.BrokenEntryID != 0 {
			fmt.Fprintf(e.stdout, "First broken entry: %d\n", chain.BrokenEntryID)
		}
	}
	if !chain.Valid {
		return exitError
	}
	return exitOK
}
