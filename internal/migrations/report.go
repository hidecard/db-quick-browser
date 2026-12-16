package migrations

import (
	"fmt"
	"html"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
)

// ReportHTML renders a self-contained HTML schema-diff report.
// PDF is produced by printing this file (browser/OS print dialog,
// "Save as PDF") — the report says so; no native PDF is claimed.
func ReportHTML(sourceLabel, targetLabel, sourceEnv, targetEnv string,
	diff model.SchemaDiff, changes []model.PlannedChange, ignored []string, now time.Time) string {
	esc := html.EscapeString
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">")
	fmt.Fprintf(&b, "<title>Schema comparison — %s to %s</title>", esc(sourceLabel), esc(targetLabel))
	b.WriteString(`<style>
body{font-family:system-ui,sans-serif;margin:2rem;color:#111;background:#fff}
h1{font-size:1.4rem} table{border-collapse:collapse;width:100%;margin:1rem 0}
th,td{border:1px solid #ccc;padding:.4rem .6rem;text-align:left;font-size:.9rem}
.add{color:#067647}.del{color:#b42318}.chg{color:#b54708}
pre{background:#f6f6f6;padding:1rem;overflow:auto;font-size:.8rem}
.meta{color:#555} @media print{body{margin:1rem}}
</style></head><body>`)
	fmt.Fprintf(&b, "<h1>Schema comparison report</h1>\n")
	fmt.Fprintf(&b, "<p class=\"meta\">Source (desired): <b>%s</b> [%s] &rarr; Target (to change): <b>%s</b> [%s]<br>Generated %s by Database Engineering Studio. Direction: what the target needs to match the source. For PDF, print this file and choose &ldquo;Save as PDF&rdquo;.</p>\n",
		esc(sourceLabel), esc(sourceEnv), esc(targetLabel), esc(targetEnv), now.UTC().Format("2006-01-02 15:04 UTC"))
	fmt.Fprintf(&b, "<p>%d tables in source, %d in target &middot; <span class=\"add\">+%d added</span> &middot; <span class=\"del\">&minus;%d removed</span> &middot; <span class=\"chg\">~%d changed</span> &middot; %d ignored</p>\n",
		diff.SourceTables, diff.TargetTables, len(diff.TablesAdded), len(diff.TablesRemoved), len(diff.TablesChanged), len(ignored))

	b.WriteString("<h2>Changes</h2>\n<table><thead><tr><th></th><th>Change</th><th>Kind</th><th>Notes</th></tr></thead><tbody>\n")
	for _, c := range changes {
		sign, cls := "~", "chg"
		if strings.HasSuffix(c.Kind, "-added") {
			sign, cls = "+", "add"
		} else if strings.HasSuffix(c.Kind, "-removed") {
			sign, cls = "&minus;", "del"
		}
		notes := []string{}
		if c.Destructive {
			notes = append(notes, "destructive")
		}
		if c.Manual {
			notes = append(notes, "manual: "+c.IrreversibleReason)
		}
		if !c.Reversible && !c.Manual {
			notes = append(notes, "irreversible: "+c.IrreversibleReason)
		}
		notes = append(notes, c.Warnings...)
		fmt.Fprintf(&b, "<tr><td class=\"%s\"><b>%s</b></td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
			cls, sign, esc(c.Summary), esc(c.Kind), esc(strings.Join(notes, "; ")))
	}
	if len(changes) == 0 {
		b.WriteString("<tr><td colspan=\"4\">No differences (after ignored changes).</td></tr>\n")
	}
	b.WriteString("</tbody></table>\n")
	if len(ignored) > 0 {
		fmt.Fprintf(&b, "<p class=\"meta\">Ignored change keys: %s</p>\n", esc(strings.Join(ignored, ", ")))
	}
	b.WriteString("<p class=\"meta\">Honest limits: check constraints and routine bodies are not introspected; view definitions are compared only where the driver exposes them. Column types are copied from the source verbatim.</p>\n")
	b.WriteString("</body></html>\n")
	return b.String()
}
