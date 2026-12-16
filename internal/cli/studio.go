package cli

// Studio Phase 13 CLI (docs/STUDIO_SPEC.md §6.1): the dbes command
// set — connection list|test, schema inspect|diff, migration
// generate|status|validate, data export, backup create|verify,
// test run. Every command supports --json, is non-interactive
// (explicit --yes for overwrites/destructive confirms), never prints
// secrets (passphrases come from a named environment variable, never
// argv), and follows the documented exit-code contract:
// 0 success · 1 failure (incl. verify/test failure) · 2 usage ·
// 3 safety-guard refusal. The dbqb alias runs the identical set.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/backup"
	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/migrations"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/phase9"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/teststudio"
)

// stripJSONFlag removes --json from args (for delegating commands)
// and reports whether it was present.
func stripJSONFlag(args []string) ([]string, bool) {
	out := []string{}
	found := false
	for _, a := range args {
		if a == "--json" {
			found = true
			continue
		}
		out = append(out, a)
	}
	return out, found
}

// jsonResult writes v as JSON; success is exit 0 (never fail(nil)).
func (e *env) jsonResult(v any) int {
	if err := writeJSON(e.stdout, v); err != nil {
		return e.fail(err)
	}
	return exitOK
}

// --- connection list|test ---

func (e *env) cmdConnection(args []string) int {
	usage := e.usage("connection")
	if len(args) == 0 {
		return e.fail(usageErr("expected `%s connection list|test`\n%s", e.prog, usage))
	}
	rest, jsonOut := stripJSONFlag(args[1:])
	switch args[0] {
	case "list":
		if jsonOut {
			rest = append(rest, "--format", "json")
		}
		return e.cmdProfiles(append([]string{"list"}, rest...))
	case "test":
		if jsonOut {
			rest = append(rest, "--format", "json")
		}
		return e.cmdPing(rest)
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr("unknown connection subcommand %q\n%s", args[0], usage))
	}
}

// --- data export ---

func (e *env) cmdData(args []string) int {
	usage := e.usage("data")
	if len(args) == 0 {
		return e.fail(usageErr("expected `%s data export`\n%s", e.prog, usage))
	}
	switch args[0] {
	case "export":
		rest, jsonOut := stripJSONFlag(args[1:])
		if jsonOut {
			hasFormat := false
			for _, a := range rest {
				if a == "--format" || strings.HasPrefix(a, "--format=") {
					hasFormat = true
				}
			}
			if !hasFormat {
				rest = append(rest, "--format", "json")
			}
		}
		return e.cmdExport(rest)
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr("unknown data subcommand %q (import is desktop-only; use query --file for SQL)\n%s", args[0], usage))
	}
}

// --- schema inspect|diff ---

func (e *env) cmdSchema(args []string) int {
	usage := e.usage("schema")
	if len(args) == 0 {
		return e.fail(usageErr("expected `%s schema inspect|diff`\n%s", e.prog, usage))
	}
	switch args[0] {
	case "inspect":
		return e.cmdSchemaInspect(args[1:])
	case "diff":
		return e.cmdSchemaDiff(args[1:])
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr("unknown schema subcommand %q\n%s", args[0], usage))
	}
}

func (e *env) connectProfileRef(ref string) (*conn, error) {
	p, err := e.resolveProfile(ref)
	if err != nil {
		return nil, err
	}
	return e.connectSQL(p)
}

func (e *env) cmdSchemaInspect(args []string) int {
	usage := e.usage("schema")
	cf := e.newFlags("schema inspect")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	table := cf.fs.String("table", "", "inspect one table in detail")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	c, err := e.connectProfileRef(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if *table != "" {
		detail, err := c.schema.Describe(ctx, *table)
		if err != nil {
			return e.fail(err)
		}
		if *jsonOut {
			return e.jsonResult(detail)
		}
		fmt.Fprintf(e.stdout, "%s (%s) — %d columns\n", detail.Table.Name,
			detail.Table.Type, len(detail.Columns))
		rows := [][]string{}
		for _, col := range detail.Columns {
			pk := ""
			if col.PK {
				pk = "PK"
			}
			nn := ""
			if col.NotNull {
				nn = "NOT NULL"
			}
			rows = append(rows, []string{col.Name, col.Type, pk, nn, col.DefaultValue})
		}
		writeTable(e.stdout, []string{"COLUMN", "TYPE", "KEY", "NULL", "DEFAULT"}, rows)
		if len(detail.Indexes) > 0 {
			fmt.Fprintln(e.stdout, "Indexes:")
			for _, ix := range detail.Indexes {
				unique := ""
				if ix.Unique {
					unique = " unique"
				}
				fmt.Fprintf(e.stdout, "  %s (%s)%s\n", ix.Name,
					strings.Join(ix.Columns, ", "), unique)
			}
		}
		if len(detail.ForeignKeys) > 0 {
			fmt.Fprintln(e.stdout, "Foreign keys:")
			for _, fk := range detail.ForeignKeys {
				fmt.Fprintf(e.stdout, "  %s -> %s.%s\n", fk.FromColumn, fk.ToTable, fk.ToColumn)
			}
		}
		return exitOK
	}

	details, err := compare.Capture(ctx, c.schema)
	if err != nil {
		return e.fail(err)
	}
	type tableSummary struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		Columns int    `json:"columns"`
		Indexes int    `json:"indexes"`
		FKs     int    `json:"foreignKeys"`
	}
	summaries := []tableSummary{}
	for _, d := range details {
		summaries = append(summaries, tableSummary{
			d.Table.Name, d.Table.Type, len(d.Columns),
			len(d.Indexes), len(d.ForeignKeys),
		})
	}
	if *jsonOut {
		return e.jsonResult(map[string]any{
			"profile": c.profile.Name, "driver": c.dialect.Name(),
			"schemaHash": compare.HashDetails(details), "tables": summaries,
		})
	}
	fmt.Fprintf(e.stdout, "%s (%s) — %d tables/views, schema hash %s\n",
		c.profile.Name, c.dialect.Name(), len(summaries),
		compare.HashDetails(details)[:16]+"…")
	rows := [][]string{}
	for _, s := range summaries {
		rows = append(rows, []string{s.Name, s.Type,
			strconv.Itoa(s.Columns), strconv.Itoa(s.Indexes), strconv.Itoa(s.FKs)})
	}
	writeTable(e.stdout, []string{"TABLE", "TYPE", "COLUMNS", "INDEXES", "FKS"}, rows)
	return exitOK
}

func (e *env) cmdSchemaDiff(args []string) int {
	usage := e.usage("schema")
	cf := e.newFlags("schema diff")
	profileA := cf.fs.String("profile-a", "", "source (desired) profile")
	profileB := cf.fs.String("profile-b", "", "target profile")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	failOnDiff := cf.fs.Bool("fail-on-diff", false, "exit 1 when schemas differ (CI gate)")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if *profileA == "" || *profileB == "" {
		return e.fail(usageErr("--profile-a and --profile-b are required\n%s", usage))
	}
	a, err := e.connectProfileRef(*profileA)
	if err != nil {
		return e.fail(err)
	}
	defer a.close()
	b, err := e.connectProfileRef(*profileB)
	if err != nil {
		return e.fail(err)
	}
	defer b.close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	diff, err := compare.Compare(ctx, a.schema, b.schema, b.dialect)
	if err != nil {
		return e.fail(err)
	}
	differs := len(diff.TablesAdded)+len(diff.TablesRemoved)+len(diff.TablesChanged) > 0
	if *jsonOut {
		if err := writeJSON(e.stdout, map[string]any{
			"source": a.profile.Name, "target": b.profile.Name,
			"differs": differs, "diff": diff,
		}); err != nil {
			return e.fail(err)
		}
	} else {
		fmt.Fprintf(e.stdout, "Schema diff %s (desired) -> %s (target)\n",
			a.profile.Name, b.profile.Name)
		if !differs {
			fmt.Fprintln(e.stdout, "Schemas match (tables, columns, indexes, FKs).")
		}
		for _, t := range diff.TablesAdded {
			fmt.Fprintf(e.stdout, "+ table %s (missing in target)\n", t)
		}
		for _, t := range diff.TablesRemoved {
			fmt.Fprintf(e.stdout, "- table %s (extra in target)\n", t)
		}
		for _, t := range diff.TablesChanged {
			fmt.Fprintf(e.stdout, "~ table %s changed\n", t.Name)
		}
		if diff.MigrationSQL != "" {
			fmt.Fprintln(e.stdout, "\nMigration SQL preview (not executed):")
			fmt.Fprintln(e.stdout, diff.MigrationSQL)
		}
	}
	if differs && *failOnDiff {
		return exitError
	}
	return exitOK
}

// --- migration generate|status|validate ---

func (e *env) cmdMigration(args []string) int {
	usage := e.usage("migration")
	if len(args) == 0 {
		return e.fail(usageErr("expected `%s migration generate|status|validate`\n%s", e.prog, usage))
	}
	switch args[0] {
	case "generate":
		return e.cmdMigrationGenerate(args[1:])
	case "status":
		return e.cmdMigrationStatus(args[1:])
	case "validate":
		return e.cmdMigrationValidate(args[1:])
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr("unknown migration subcommand %q (apply is desktop-only: typed confirm in Migration Studio)\n%s", args[0], usage))
	}
}

func (e *env) cmdMigrationGenerate(args []string) int {
	usage := e.usage("migration")
	cf := e.newFlags("migration generate")
	source := cf.fs.String("source", "", "source (desired) profile")
	target := cf.fs.String("target", "", "target profile")
	from := cf.fs.String("from", "", "alias of --source")
	to := cf.fs.String("to", "", "alias of --target")
	name := cf.fs.String("name", "migration", "migration name")
	outDir := cf.fs.String("out", "", "write up/down files to this directory")
	yes := cf.fs.Bool("yes", false, "confirm overwriting existing files")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if *source == "" {
		*source = *from
	}
	if *target == "" {
		*target = *to
	}
	if *source == "" || *target == "" {
		return e.fail(usageErr("--source and --target are required\n%s", usage))
	}
	a, err := e.connectProfileRef(*source)
	if err != nil {
		return e.fail(err)
	}
	defer a.close()
	b, err := e.connectProfileRef(*target)
	if err != nil {
		return e.fail(err)
	}
	defer b.close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	sourceDetails, err := compare.Capture(ctx, a.schema)
	if err != nil {
		return e.fail(err)
	}
	targetDetails, err := compare.Capture(ctx, b.schema)
	if err != nil {
		return e.fail(err)
	}
	version := migrations.Version(*name, time.Now())
	plan := migrations.Generate(sourceDetails, targetDetails, nil, nil,
		b.dialect, *name, version, nil)

	files := []string{}
	if *outDir != "" {
		if err := os.MkdirAll(*outDir, 0o750); err != nil {
			return e.fail(err)
		}
		base := filepath.Join(*outDir, version+"_"+migrations.Slug(*name))
		header := fmt.Sprintf("-- Database Engineering Studio migration\n-- version: %s\n-- name: %s\n-- checksum: %s\n-- status: pending\n\n",
			version, *name, plan.Checksum)
		for suffix, sqlText := range map[string]string{
			".up.sql": plan.UpSQL, ".down.sql": plan.DownSQL,
		} {
			path := base + suffix
			if _, err := os.Stat(path); err == nil && !*yes {
				return e.fail(guardErr(
					"%s already exists — re-run with --yes to overwrite", path))
			}
			if err := os.WriteFile(path, []byte(header+sqlText+"\n"), 0o600); err != nil {
				return e.fail(err)
			}
			files = append(files, path)
		}
		sort.Strings(files)
	}
	if *jsonOut {
		return e.jsonResult(map[string]any{
			"plan": plan, "files": files,
			"note": "Generated only — nothing was executed. Apply in Migration Studio (typed confirm).",
		})
	}
	fmt.Fprintf(e.stdout, "Migration %s %q (%s -> %s)\n", version, *name,
		a.profile.Name, b.profile.Name)
	fmt.Fprintf(e.stdout, "Changes: %d · destructive: %v · irreversible: %v · checksum %s\n",
		len(plan.Changes), plan.Destructive, plan.Irreversible, plan.Checksum[:16]+"…")
	for _, w := range plan.Warnings {
		fmt.Fprintf(e.stdout, "warning: %s\n", w)
	}
	if len(files) > 0 {
		for _, f := range files {
			fmt.Fprintf(e.stdout, "wrote %s\n", f)
		}
	} else {
		fmt.Fprintln(e.stdout, "\n-- up --")
		fmt.Fprintln(e.stdout, plan.UpSQL)
		fmt.Fprintln(e.stdout, "-- down --")
		fmt.Fprintln(e.stdout, plan.DownSQL)
	}
	fmt.Fprintln(e.stdout, "Nothing was executed. Apply in Migration Studio (typed confirm).")
	return exitOK
}

func (e *env) cmdMigrationStatus(args []string) int {
	usage := e.usage("migration")
	cf := e.newFlags("migration status")
	profileRef := cf.fs.String("profile", "", "only migrations targeting this profile")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if err := e.openStore(); err != nil {
		return e.fail(err)
	}
	var targetID int64 = -1
	if *profileRef != "" {
		p, err := e.resolveProfile(*profileRef)
		if err != nil {
			return e.fail(err)
		}
		targetID = p.ID
	}
	saved, err := e.store.ListMigrations()
	if err != nil {
		return e.fail(err)
	}
	type row struct {
		Version  string `json:"version"`
		Name     string `json:"name"`
		Status   string `json:"status"`
		Target   string `json:"target"`
		Driver   string `json:"driver"`
		Checksum string `json:"checksum"`
		LastRun  string `json:"lastRun,omitempty"`
	}
	rows := []row{}
	for _, m := range saved {
		if targetID >= 0 && m.TargetProfileID != targetID {
			continue
		}
		r := row{m.Version, m.Name, m.Status, m.TargetLabel,
			m.TargetDriver, m.Checksum, ""}
		if runs, err := e.store.ListMigrationRuns(m.ID); err == nil && len(runs) > 0 {
			r.LastRun = runs[0].Direction + " " + runs[0].Status + " " + runs[0].StartedAt
		}
		rows = append(rows, r)
	}
	if *jsonOut {
		return e.jsonResult(rows)
	}
	if len(rows) == 0 {
		fmt.Fprintln(e.stdout, "No saved migrations. Generate one in Migration Studio or with `migration generate`.")
		return exitOK
	}
	table := [][]string{}
	for _, r := range rows {
		table = append(table, []string{r.Version, r.Name, r.Status,
			r.Target, r.Driver, r.LastRun})
	}
	writeTable(e.stdout,
		[]string{"VERSION", "NAME", "STATUS", "TARGET", "DRIVER", "LAST RUN"}, table)
	return exitOK
}

type migrationValidation struct {
	Version string `json:"version"`
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail"`
}

func (e *env) cmdMigrationValidate(args []string) int {
	usage := e.usage("migration")
	cf := e.newFlags("migration validate")
	dir := cf.fs.String("dir", "", "validate migration files in this directory instead of app.db")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	var results []migrationValidation
	if *dir != "" {
		results, err = validateMigrationDir(*dir)
		if err != nil {
			return e.fail(err)
		}
	} else {
		if err := e.openStore(); err != nil {
			return e.fail(err)
		}
		saved, err := e.store.ListMigrations()
		if err != nil {
			return e.fail(err)
		}
		seenVersion := map[string]bool{}
		seenChecksum := map[string]bool{}
		for _, m := range saved {
			v := migrationValidation{Version: m.Version, Name: m.Name, OK: true,
				Detail: "checksum ok"}
			recomputed := migrations.Checksum(m.Version, m.Name, m.UpSQL, m.DownSQL)
			switch {
			case recomputed != m.Checksum:
				v.OK = false
				v.Detail = "checksum mismatch — migration was modified after generation"
			case seenVersion[m.Version]:
				v.OK = false
				v.Detail = "duplicate version"
			case seenChecksum[m.Checksum]:
				v.OK = false
				v.Detail = "duplicate checksum (same migration saved twice)"
			}
			seenVersion[m.Version] = true
			seenChecksum[m.Checksum] = true
			results = append(results, v)
		}
	}
	if results == nil {
		results = []migrationValidation{}
	}
	allOK := true
	for _, r := range results {
		if !r.OK {
			allOK = false
		}
	}
	if *jsonOut {
		if err := writeJSON(e.stdout, map[string]any{
			"ok": allOK, "migrations": results,
		}); err != nil {
			return e.fail(err)
		}
	} else {
		if len(results) == 0 {
			fmt.Fprintln(e.stdout, "No migrations to validate.")
		}
		for _, r := range results {
			mark := "OK  "
			if !r.OK {
				mark = "FAIL"
			}
			fmt.Fprintf(e.stdout, "%s %s %s — %s\n", mark, r.Version, r.Name, r.Detail)
		}
	}
	if !allOK {
		return exitError
	}
	return exitOK
}

// validateMigrationDir checks *.up.sql/*.down.sql pairs with the
// Studio header: checksum recomputed from version/name/up/down.
func validateMigrationDir(dir string) ([]migrationValidation, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	ups := map[string]string{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".up.sql") {
			ups[strings.TrimSuffix(entry.Name(), ".up.sql")] = entry.Name()
		}
	}
	bases := make([]string, 0, len(ups))
	for base := range ups {
		bases = append(bases, base)
	}
	sort.Strings(bases)
	parse := func(path string) (header map[string]string, body string, err error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", err
		}
		header = map[string]string{}
		lines := strings.Split(string(data), "\n")
		i := 0
		// Consume only the Studio header block; the body (which has
		// its own comment lines) must survive byte-for-byte so the
		// checksum recomputes exactly.
		for ; i < len(lines); i++ {
			line := strings.TrimSpace(lines[i])
			if line == "-- Database Engineering Studio migration" {
				continue
			}
			if strings.HasPrefix(line, "-- ") && strings.Contains(line, ":") {
				parts := strings.SplitN(strings.TrimPrefix(line, "-- "), ":", 2)
				key := strings.TrimSpace(parts[0])
				switch key {
				case "version", "name", "checksum", "status":
					header[key] = strings.TrimSpace(parts[1])
					continue
				}
			}
			break
		}
		if i < len(lines) && strings.TrimSpace(lines[i]) == "" {
			i++ // blank line after the header
		}
		body = strings.TrimSuffix(strings.Join(lines[i:], "\n"), "\n")
		return header, body, nil
	}
	results := []migrationValidation{}
	for _, base := range bases {
		upHeader, upBody, err := parse(filepath.Join(dir, base+".up.sql"))
		if err != nil {
			return nil, err
		}
		v := migrationValidation{
			Version: upHeader["version"], Name: upHeader["name"], OK: true,
			Detail: "checksum ok",
		}
		downPath := filepath.Join(dir, base+".down.sql")
		_, downBody, err := parse(downPath)
		if err != nil {
			v.OK = false
			v.Detail = "missing down file: " + base + ".down.sql"
			results = append(results, v)
			continue
		}
		if upHeader["checksum"] == "" {
			v.OK = false
			v.Detail = "no checksum header (not a Studio migration file)"
		} else if migrations.Checksum(v.Version, v.Name, upBody, downBody) != upHeader["checksum"] &&
			migrations.Checksum(v.Version, v.Name, upBody+"\n", downBody) != upHeader["checksum"] &&
			migrations.Checksum(v.Version, v.Name, upBody, downBody+"\n") != upHeader["checksum"] {
			v.OK = false
			v.Detail = "checksum mismatch — file modified after generation"
		}
		results = append(results, v)
	}
	return results, nil
}

// --- backup create|verify ---

func (e *env) cmdBackup(args []string) int {
	usage := e.usage("backup")
	if len(args) == 0 {
		return e.fail(usageErr("expected `%s backup create|verify`\n%s", e.prog, usage))
	}
	switch args[0] {
	case "create":
		return e.cmdBackupCreate(args[1:])
	case "verify":
		return e.cmdBackupVerify(args[1:])
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr("unknown backup subcommand %q\n%s", args[0], usage))
	}
}

// passphraseFromEnv reads a passphrase from the named environment
// variable (never argv, so it stays out of shell history/process
// lists) and registers it for output scrubbing.
func (e *env) passphraseFromEnv(varName string) (string, error) {
	if varName == "" {
		return "", nil
	}
	value := os.Getenv(varName)
	if value == "" {
		return "", usageErr("environment variable %s is empty or unset", varName)
	}
	e.scrub = append(e.scrub, value)
	return value, nil
}

func (e *env) cmdBackupCreate(args []string) int {
	usage := e.usage("backup")
	cf := e.newFlags("backup create")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	out := cf.fs.String("out", "", "output backup file")
	table := cf.fs.String("table", "", "single-table backup (SQL dump)")
	compress := cf.fs.Bool("compress", false, "gzip compress")
	passEnv := cf.fs.String("passphrase-env", "", "env var holding the encryption passphrase")
	yes := cf.fs.Bool("yes", false, "confirm overwriting an existing file")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	if *out == "" {
		return e.fail(usageErr("--out <file> is required\n%s", usage))
	}
	passphrase, err := e.passphraseFromEnv(*passEnv)
	if err != nil {
		return e.fail(err)
	}
	if _, err := os.Stat(*out); err == nil && !*yes {
		return e.fail(guardErr("%s already exists — re-run with --yes to overwrite", *out))
	}
	c, err := e.connectProfileRef(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()

	scope := "full"
	kind := "sql"
	if *table != "" {
		scope = "table"
	} else if c.dialect.Name() == "sqlite" {
		kind = "sqlite-file"
	}
	var countNames []string
	if *table != "" {
		countNames = []string{*table}
	}
	counts, err := backup.TableCounts(ctx, c.db, c.dialect, c.schema, countNames)
	if err != nil {
		return e.fail(err)
	}
	if *table != "" && len(counts) == 0 {
		return e.fail(model.NewError("unknown_table", "Table not found: "+*table, "", false))
	}
	dir := filepath.Dir(*out)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return e.fail(err)
	}
	plainTmp, err := os.CreateTemp(dir, ".dbes-backup-plain-*")
	if err != nil {
		return e.fail(err)
	}
	plainPath := plainTmp.Name()
	plainTmp.Close()
	_ = os.Remove(plainPath)
	defer os.Remove(plainPath)
	if *table != "" {
		_, err = backup.DumpTable(ctx, c.db, c.dialect, c.schema, *table, plainPath, nil)
	} else {
		_, err = backup.Dump(ctx, c.db, c.dialect, c.schema, c.profile.Path, plainPath, nil)
	}
	if err != nil {
		return e.fail(err)
	}
	plainSHA, err := backup.SHA256File(plainPath)
	if err != nil {
		return e.fail(err)
	}
	current := plainPath
	var temps []string
	defer func() {
		for _, t := range temps {
			_ = os.Remove(t)
		}
	}()
	if *compress {
		gzPath := plainPath + ".gz"
		temps = append(temps, gzPath)
		if err := backup.GzipFile(current, gzPath); err != nil {
			return e.fail(err)
		}
		current = gzPath
	}
	if passphrase != "" {
		encPath := plainPath + ".enc"
		temps = append(temps, encPath)
		if err := backup.EncryptFile(current, encPath, passphrase); err != nil {
			return e.fail(err)
		}
		current = encPath
	}
	if err := os.Rename(current, *out); err != nil {
		data, readErr := os.ReadFile(current)
		if readErr != nil {
			return e.fail(err)
		}
		if err := os.WriteFile(*out, data, 0o600); err != nil { // #nosec G703 -- local CLI: output path is explicitly named by the user running it
			return e.fail(err)
		}
	}
	_ = os.Chmod(*out, 0o600)
	finalSHA, err := backup.SHA256File(*out)
	if err != nil {
		return e.fail(err)
	}
	info, _ := os.Stat(*out)
	var totalRows int64
	for _, t := range counts {
		totalRows += t.Rows
	}
	database := c.profile.Database
	if database == "" {
		database = filepath.Base(c.profile.Path)
	}
	manifest := model.BackupManifest{
		Format: "dbes-backup-manifest", Version: 1,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		ProfileName: c.profile.Name, Driver: c.dialect.Name(),
		Database: database, Scope: scope, Table: *table, Kind: kind,
		FileName: filepath.Base(*out), Bytes: info.Size(),
		SHA256: finalSHA, PlainSHA256: plainSHA,
		Compressed: *compress, Encrypted: passphrase != "",
		Tables: counts, TotalRows: totalRows,
		Notes: []string{"Created by dbes backup create. Verify with `dbes backup verify --file " + *out + " --restore-test`."},
	}
	if err := backup.WriteManifest(*out, manifest); err != nil {
		return e.fail(err)
	}
	// Record in the shared catalogue/history.
	entry := model.BackupEntry{
		ProfileID: c.profile.ID, ProfileName: c.profile.Name,
		Driver: c.dialect.Name(), Scope: scope, Table: *table,
		FilePath: *out, Kind: kind, Bytes: info.Size(), SHA256: finalSHA,
		Compressed: *compress, Encrypted: passphrase != "",
		Status: "unverified", CreatedAt: manifest.CreatedAt,
	}
	if e.store != nil {
		if saved, err := e.store.AddBackup(entry, manifest); err == nil {
			entry = saved
		}
		_ = e.store.AddAudit(model.AuditEntry{
			ProfileID: c.profile.ID, ProfileName: c.profile.Name,
			Table: "(backup)", Kind: "backup", Affected: totalRows,
			SQLPreview: fmt.Sprintf("CLI backup %s (%s, %d tables, %d rows)",
				filepath.Base(*out), scope, len(counts), totalRows),
		})
	}
	entry.Tables = counts
	entry.TotalRows = totalRows
	entry.FileExists = true
	if *jsonOut {
		return e.jsonResult(entry)
	}
	fmt.Fprintf(e.stdout, "Backup created: %s (%d bytes, %d tables, %d rows, status unverified)\n",
		*out, info.Size(), len(counts), totalRows)
	fmt.Fprintf(e.stdout, "Manifest: %s\nVerify: %s backup verify --file %s --restore-test\n",
		backup.ManifestPath(*out), e.prog, *out)
	return exitOK
}

func (e *env) cmdBackupVerify(args []string) int {
	usage := e.usage("backup")
	cf := e.newFlags("backup verify")
	file := cf.fs.String("file", "", "backup file to verify")
	passEnv := cf.fs.String("passphrase-env", "", "env var holding the encryption passphrase")
	restoreTest := cf.fs.Bool("restore-test", false, "restore into scratch SQLite and compare counts")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) == 1 && *file == "" {
		*file = pos[0]
		pos = nil
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if *file == "" {
		return e.fail(usageErr("--file <backup> is required\n%s", usage))
	}
	passphrase, err := e.passphraseFromEnv(*passEnv)
	if err != nil {
		return e.fail(err)
	}
	var manifest *model.BackupManifest
	if m, err := backup.ReadManifest(*file); err == nil {
		manifest = &m
	}
	result := backup.VerifyFile(*file, manifest, backup.VerifyOptions{
		Passphrase: passphrase, RestoreTest: *restoreTest,
	})
	if *jsonOut {
		if err := writeJSON(e.stdout, result); err != nil {
			return e.fail(err)
		}
	} else {
		for _, check := range result.Checks {
			fmt.Fprintln(e.stdout, check)
		}
		fmt.Fprintf(e.stdout, "%s — %s (restore test: %s)\n",
			map[bool]string{true: "VERIFIED", false: "FAILED"}[result.Passed],
			result.Detail, result.RestoreTest)
	}
	if !result.Passed {
		return exitError
	}
	return exitOK
}

// --- test run (basic) ---

type cliTest struct {
	Name   string `json:"name"`
	SQL    string `json:"sql"`
	Expect string `json:"expect"`
}

type cliTestResult struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
	Rows   int    `json:"rows"`
}

func (e *env) cmdTest(args []string) int {
	usage := e.usage("test")
	if len(args) == 0 || args[0] != "run" {
		if len(args) > 0 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
			fmt.Fprint(e.stdout, usage)
			return exitOK
		}
		return e.fail(usageErr("expected `%s test run`\n%s", e.prog, usage))
	}
	cf := e.newFlags("test run")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	file := cf.fs.String("file", "", "JSON test file ({tests:[{name,sql,expect}]})")
	suiteFile := cf.fs.String("suite", "", "Testing Studio suite JSON (project tests/*.json)")
	reportFile := cf.fs.String("report", "", "write the suite report to this file (.html or .json)")
	table := cf.fs.String("table", "", "run basic data-quality checks on this table")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args[1:])
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	modes := 0
	for _, v := range []string{*file, *suiteFile, *table} {
		if v != "" {
			modes++
		}
	}
	if modes != 1 {
		return e.fail(usageErr("give exactly one of --suite suite.json, --file tests.json or --table T\n%s", usage))
	}
	c, err := e.connectProfileRef(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if *suiteFile != "" {
		return e.runSuiteFile(ctx, c, *suiteFile, *reportFile, *jsonOut)
	}
	var results []cliTestResult
	if *table != "" {
		results, err = e.runQualityTests(ctx, c, *table)
		if err != nil {
			return e.fail(err)
		}
	} else {
		tests, err := loadCLITests(*file)
		if err != nil {
			return e.fail(err)
		}
		results = e.runSQLTests(ctx, c, tests)
	}
	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	if *jsonOut {
		if err := writeJSON(e.stdout, map[string]any{
			"profile": c.profile.Name, "passed": passed,
			"failed": len(results) - passed, "tests": results,
		}); err != nil {
			return e.fail(err)
		}
	} else {
		for _, r := range results {
			mark := "PASS"
			if !r.Passed {
				mark = "FAIL"
			}
			fmt.Fprintf(e.stdout, "%s %s — %s\n", mark, r.Name, r.Detail)
		}
		fmt.Fprintf(e.stdout, "%d/%d tests passed\n", passed, len(results))
	}
	if passed != len(results) {
		return exitError
	}
	return exitOK
}

func loadCLITests(path string) ([]cliTest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var wrapped struct {
		Tests []cliTest `json:"tests"`
	}
	if err := json.Unmarshal(data, &wrapped); err == nil && len(wrapped.Tests) > 0 {
		return wrapped.Tests, nil
	}
	var bare []cliTest
	if err := json.Unmarshal(data, &bare); err != nil {
		return nil, usageErr("test file is not valid JSON: %s", err)
	}
	if len(bare) == 0 {
		return nil, usageErr("test file contains no tests")
	}
	return bare, nil
}

// runSQLTests runs read-only SQL assertions. Non-SELECT statements
// are refused per-test (guard), never executed.
func (e *env) runSQLTests(ctx context.Context, c *conn, tests []cliTest) []cliTestResult {
	results := []cliTestResult{}
	for _, test := range tests {
		name := test.Name
		if name == "" {
			name = test.SQL
		}
		kind := c.dialect.Classify(test.SQL)
		if kind != drivers.KindSelect {
			results = append(results, cliTestResult{
				Name: name, Passed: false,
				Detail: "refused: tests run read-only, statement kind is " + string(kind),
			})
			continue
		}
		res, err := query.RunQueryCap(ctx, c.db, c.dialect, test.SQL,
			true, e.queryTimeout(c.profile), 1000)
		if err != nil {
			results = append(results, cliTestResult{
				Name: name, Passed: false, Detail: "error: " + errText(err),
			})
			continue
		}
		passed, detail := evalExpect(test.Expect, res)
		results = append(results, cliTestResult{
			Name: name, Passed: passed, Detail: detail, Rows: res.RowsReturned,
		})
	}
	return results
}

func evalExpect(expect string, res model.QueryResult) (bool, string) {
	expect = strings.TrimSpace(expect)
	if expect == "" || expect == "no-error" {
		return true, fmt.Sprintf("query ok, %d row(s)", res.RowsReturned)
	}
	scalar := ""
	if len(res.Rows) > 0 && len(res.Rows[0]) > 0 {
		scalar = res.Rows[0][0].Value
	}
	compareNum := func(actual float64, op string, want float64) bool {
		switch op {
		case ">=":
			return actual >= want
		case "<=":
			return actual <= want
		case "==":
			return actual == want
		case "!=":
			return actual != want
		case ">":
			return actual > want
		case "<":
			return actual < want
		}
		return false
	}
	for _, prefix := range []string{"rows", "scalar"} {
		if !strings.HasPrefix(expect, prefix) {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(expect, prefix))
		for _, op := range []string{">=", "<=", "==", "!=", ">", "<"} {
			if !strings.HasPrefix(rest, op) {
				continue
			}
			wantText := strings.TrimSpace(strings.TrimPrefix(rest, op))
			if prefix == "scalar" && (op == "==" || op == "!=") {
				if _, err := strconv.ParseFloat(wantText, 64); err != nil {
					passed := scalar == wantText
					if op == "!=" {
						passed = !passed
					}
					return passed, fmt.Sprintf("scalar %q %s %q", scalar, op, wantText)
				}
			}
			want, err := strconv.ParseFloat(wantText, 64)
			if err != nil {
				return false, "invalid expect value: " + expect
			}
			actual := float64(res.RowsReturned)
			actualText := strconv.Itoa(res.RowsReturned)
			if prefix == "scalar" {
				actual, err = strconv.ParseFloat(scalar, 64)
				if err != nil {
					return false, fmt.Sprintf("scalar %q is not numeric", scalar)
				}
				actualText = scalar
			}
			return compareNum(actual, op, want),
				fmt.Sprintf("%s %s %s %s", prefix, actualText, op, wantText)
		}
		return false, "invalid expect: " + expect + " (use rows>=N, scalar==VALUE, no-error)"
	}
	return false, "invalid expect: " + expect + " (use rows>=N, scalar==VALUE, no-error)"
}

// runQualityTests turns the data-quality report into basic tests:
// table readable, no orphan FK rows, no duplicate groups.
func (e *env) runQualityTests(ctx context.Context, c *conn, table string) ([]cliTestResult, error) {
	detail, err := c.schema.Describe(ctx, table)
	if err != nil {
		return nil, err
	}
	report, err := phase9.RunQualityChecks(ctx, c.db, c.dialect, detail)
	if err != nil {
		return nil, err
	}
	results := []cliTestResult{
		{Name: table + " readable", Passed: true,
			Detail: fmt.Sprintf("%d row(s) sampled", report.RowCount),
			Rows:   int(report.RowCount)},
	}
	orphans := int64(0)
	for _, fk := range report.Orphans {
		orphans += fk.Orphans
	}
	results = append(results, cliTestResult{
		Name:   table + " has no orphan foreign keys",
		Passed: orphans == 0,
		Detail: fmt.Sprintf("%d orphan row(s) across %d FK check(s)", orphans, len(report.Orphans)),
	})
	dupes := report.DuplicateGroups
	results = append(results, cliTestResult{
		Name:   table + " has no duplicate key groups",
		Passed: dupes == 0,
		Detail: fmt.Sprintf("%d duplicate group(s)", dupes),
	})
	return results, nil
}

// runSuiteFile runs a Testing Studio suite (project tests/*.json)
// read-only for CI: exit 1 when any test fails or errors, 0 when
// all enabled tests pass. --report writes HTML/JSON by extension.
func (e *env) runSuiteFile(ctx context.Context, c *conn, path, reportPath string, jsonOut bool) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return e.fail(err)
	}
	suite, err := teststudio.ParseJSON(string(data))
	if err != nil {
		return e.fail(usageErr("%s", errText(err)))
	}
	report := teststudio.RunSuite(ctx, suite, c.db, c.dialect, c.profile.Name)
	if reportPath != "" {
		var text string
		if strings.HasSuffix(strings.ToLower(reportPath), ".html") {
			text = teststudio.ReportHTML(report)
		} else {
			text, err = teststudio.ReportJSON(report)
			if err != nil {
				return e.fail(err)
			}
		}
		if err := os.WriteFile(reportPath, []byte(text), 0o600); err != nil { // #nosec G703 -- local CLI: report path is explicitly named by the user running it
			return e.fail(err)
		}
	}
	if jsonOut {
		if err := writeJSON(e.stdout, report); err != nil {
			return e.fail(err)
		}
	} else {
		for _, r := range report.Results {
			fmt.Fprintf(e.stdout, "%s %s — %s\n", strings.ToUpper(r.Status), r.Name, r.Detail)
		}
		fmt.Fprintf(e.stdout, "%d passed, %d failed, %d skipped, %d errors\n",
			report.Passed, report.Failed, report.Skipped, report.Errors)
	}
	if report.Failed > 0 || report.Errors > 0 {
		return exitError
	}
	return exitOK
}
