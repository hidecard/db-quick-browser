package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/export"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/nosql"
	"dbquickbrowser/internal/phase9"
	"dbquickbrowser/internal/power"
	"dbquickbrowser/internal/query"
)

// --- profiles list ---

func (e *env) cmdProfiles(args []string) int {
	usage := e.usage("profiles")
	if len(args) == 0 || args[0] != "list" {
		if len(args) > 0 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
			fmt.Fprint(e.stdout, usage)
			return exitOK
		}
		return e.fail(usageErr("expected `%s profiles list`\n%s", e.prog, usage))
	}
	cf := e.newFlags("profiles list")
	format := cf.fs.String("format", "table", "table|json")
	jsonOut := cf.fs.Bool("json", false, "JSON output")
	pos, err := e.parse(cf, usage, args[1:])
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if *jsonOut {
		*format = "json"
	}
	if *format != "table" && *format != "json" {
		return e.fail(usageErr("--format must be table or json\n%s", usage))
	}
	if err := e.openStore(); err != nil {
		return e.fail(err)
	}
	profiles, err := e.store.ListProfiles()
	if err != nil {
		return e.fail(err)
	}
	type row struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Driver   string `json:"driver"`
		Host     string `json:"host"`
		Database string `json:"database"`
		Group    string `json:"group"`
		ReadOnly bool   `json:"readOnly"`
	}
	rows := make([]row, 0, len(profiles))
	for _, p := range profiles {
		host, database := p.Host, p.Database
		if p.Port > 0 && host != "" {
			host = host + ":" + strconv.Itoa(p.Port)
		}
		if strings.EqualFold(p.Driver, "sqlite") || p.Driver == "" {
			host, database = "-", p.Path
		}
		if host == "" {
			host = "-"
		}
		rows = append(rows, row{p.ID, p.Name, p.Driver, host, database, p.Group, p.ReadOnly})
	}
	if *format == "json" {
		if err := writeJSON(e.stdout, rows); err != nil {
			return e.fail(err)
		}
		return exitOK
	}
	if len(rows) == 0 {
		fmt.Fprintln(e.stdout, "No profiles saved yet — add one in the desktop app.")
		return exitOK
	}
	table := make([][]string, len(rows))
	for i, r := range rows {
		ro := "no"
		if r.ReadOnly {
			ro = "yes"
		}
		table[i] = []string{strconv.FormatInt(r.ID, 10), r.Name, r.Driver,
			r.Host, r.Database, r.Group, ro}
	}
	writeTable(e.stdout,
		[]string{"ID", "NAME", "DRIVER", "HOST", "DATABASE", "GROUP", "READ-ONLY"}, table)
	return exitOK
}

// --- ping ---

func (e *env) cmdPing(args []string) int {
	usage := e.usage("ping")
	cf := e.newFlags("ping")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	format := cf.fs.String("format", "table", "table|json")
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
	if *jsonOut {
		*format = "json"
	}
	if *format != "table" && *format != "json" {
		return e.fail(usageErr("--format must be table or json\n%s", usage))
	}
	p, err := e.resolveProfile(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	start := time.Now()
	var serverVersion string
	if drivers.IsNoSQL(p.Driver) {
		if p.SSHEnabled {
			return e.fail(fmt.Errorf(
				"SSH tunnel is not available for Redis/MongoDB profiles yet"))
		}
		ctx, cancel := context.WithTimeout(context.Background(), connectTimeout(p))
		defer cancel()
		secret := e.secretFor(p.SecretRef)
		if strings.EqualFold(p.Driver, "redis") {
			serverVersion, err = nosql.RedisPing(ctx, p, secret)
		} else {
			serverVersion, err = nosql.MongoPing(ctx, p, secret)
		}
		if err != nil {
			return e.fail(err)
		}
		_ = e.store.TouchProfile(p.ID)
	} else {
		c, err := e.connectSQL(p)
		if err != nil {
			return e.fail(err)
		}
		defer c.close()
		ctx, cancel := context.WithTimeout(context.Background(), connectTimeout(p))
		defer cancel()
		serverVersion, _ = c.dialect.ServerVersion(ctx, c.db)
		if serverVersion != "" {
			serverVersion = c.dialect.Name() + " " + serverVersion
		} else {
			serverVersion = c.dialect.Name()
		}
	}
	ms := time.Since(start).Milliseconds()
	if *format == "json" {
		err := writeJSON(e.stdout, map[string]any{
			"ok": true, "profile": p.Name, "driver": strings.ToLower(p.Driver),
			"serverVersion": serverVersion, "readOnly": p.ReadOnly, "durationMs": ms,
		})
		if err != nil {
			return e.fail(err)
		}
		return exitOK
	}
	ro := ""
	if p.ReadOnly {
		ro = " · read-only"
	}
	fmt.Fprintf(e.stdout, "OK %s (%s) %s · %d ms%s\n",
		p.Name, strings.ToLower(p.Driver), serverVersion, ms, ro)
	return exitOK
}

// --- query ---

func (e *env) cmdQuery(args []string) int {
	usage := e.usage("query")
	cf := e.newFlags("query")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	format := cf.fs.String("format", "table", "table|csv|json")
	limit := cf.fs.Int("limit", 0, "max rows per statement (default: app result cap)")
	file := cf.fs.String("file", "", "read SQL from this file instead of the argument")
	yes := cf.fs.Bool("yes", false, "confirm destructive statements")
	cf.fs.BoolVar(yes, "y", false, "confirm destructive statements")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	switch *format {
	case "table", "csv", "json":
	default:
		return e.fail(usageErr("--format must be table, csv or json\n%s", usage))
	}
	if *limit < 0 {
		return e.fail(usageErr("--limit must be positive\n%s", usage))
	}
	var sqlText string
	if *file != "" {
		if len(pos) > 0 {
			return e.fail(usageErr("give SQL either as an argument or with --file, not both\n%s", usage))
		}
		data, err := os.ReadFile(*file)
		if err != nil {
			return e.fail(err)
		}
		sqlText = string(data)
	} else {
		sqlText = strings.Join(pos, " ")
	}
	if strings.TrimSpace(sqlText) == "" {
		return e.fail(usageErr("no SQL given\n%s", usage))
	}
	p, err := e.resolveProfile(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	c, err := e.connectSQL(p)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()

	statements := query.SplitSQLText(c.dialect.Name(), sqlText)
	if len(statements) == 0 {
		return e.fail(usageErr("no SQL statement found\n%s", usage))
	}
	// Guard-check every statement before running any of them, so a
	// file never partially executes and then refuses.
	for _, stmt := range statements {
		kind := c.dialect.Classify(stmt)
		if p.ReadOnly && kind != drivers.KindSelect {
			return e.fail(guardErr(
				"profile %q is read-only — only SELECT statements can run (statement kind: %s)",
				p.Name, kind))
		}
		if analysis := drivers.AnalyzeStatement(stmt); analysis.NeedsConfirm != "" && !*yes {
			return e.fail(guardErr("%s Re-run with --yes to confirm.", analysis.Message))
		}
	}
	capRows := *limit
	if capRows <= 0 {
		capRows = e.settings().ResultCap
	}
	results := make([]model.QueryResult, 0, len(statements))
	for i, stmt := range statements {
		res, runErr := query.RunQueryCap(context.Background(), c.db, c.dialect,
			stmt, p.ReadOnly, e.queryTimeout(p), capRows)
		kind := res.Kind
		if kind == "" {
			kind = string(c.dialect.Classify(stmt))
		}
		entry := model.HistoryEntry{
			ProfileID: p.ID, SQL: stmt, Kind: kind,
			DurationMs: res.DurationMs, RowsReturned: res.RowsReturned,
			RowsAffected: res.RowsAffected, Success: runErr == nil,
		}
		if runErr != nil {
			entry.Error = runErr.Error()
		}
		_ = e.store.AddHistory(entry)
		if runErr != nil {
			// Show results already produced before reporting failure.
			e.writeQueryResults(results, *format)
			if len(statements) > 1 {
				return e.fail(fmt.Errorf("statement %d of %d failed: %s",
					i+1, len(statements), errText(runErr)))
			}
			return e.fail(runErr)
		}
		results = append(results, res)
	}
	if err := e.writeQueryResults(results, *format); err != nil {
		return e.fail(err)
	}
	return exitOK
}

// writeQueryResults renders 1..n statement results. JSON is a single
// object for one statement, an array for several.
func (e *env) writeQueryResults(results []model.QueryResult, format string) error {
	if format == "json" && len(results) > 1 {
		objs := make([]map[string]any, len(results))
		for i, res := range results {
			objs[i] = queryResultJSON(res)
		}
		return writeJSON(e.stdout, objs)
	}
	for i, res := range results {
		if i > 0 && format != "json" {
			fmt.Fprintln(e.stdout)
		}
		if err := e.writeQueryResult(res, format); err != nil {
			return err
		}
	}
	return nil
}

// --- export ---

func (e *env) cmdExport(args []string) int {
	usage := e.usage("export")
	cf := e.newFlags("export")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	table := cf.fs.String("table", "", "table to export")
	format := cf.fs.String("format", "csv", "csv|json|ndjson|sql|xlsx")
	out := cf.fs.String("out", "", "output file (default: stdout)")
	limit := cf.fs.Int64("limit", 0, "max rows (default: all, streamed)")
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
	if strings.TrimSpace(*table) == "" {
		return e.fail(usageErr("--table is required\n%s", usage))
	}
	switch *format {
	case "csv", "json", "ndjson", "sql", "xlsx":
	default:
		return e.fail(usageErr("--format must be csv, json, ndjson, sql or xlsx\n%s", usage))
	}
	if *limit < 0 {
		return e.fail(usageErr("--limit must be positive\n%s", usage))
	}
	if *format == "xlsx" && (*out == "" || *out == "-") {
		return e.fail(usageErr("xlsx export needs --out <file> (binary format)\n%s", usage))
	}
	p, err := e.resolveProfile(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	c, err := e.connectSQL(p)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	detail, err := c.schema.Describe(ctx, *table)
	if err != nil {
		return e.fail(err)
	}
	cols := make([]string, len(detail.Columns))
	for i, col := range detail.Columns {
		cols[i] = c.dialect.QuoteIdent(col.Name)
	}
	sqlText := "SELECT " + strings.Join(cols, ", ") +
		" FROM " + c.dialect.QuoteIdent(detail.Table.Name)
	if len(detail.KeyColumns) > 0 {
		keys := make([]string, len(detail.KeyColumns))
		for i, k := range detail.KeyColumns {
			keys[i] = c.dialect.QuoteIdent(k)
		}
		sqlText += " ORDER BY " + strings.Join(keys, ", ")
	}
	if *limit > 0 {
		sqlText += drivers.LimitSuffix(c.dialect, int(*limit), len(detail.KeyColumns) > 0)
	}
	rows, err := c.db.QueryContext(ctx, sqlText)
	if err != nil {
		return e.fail(err)
	}
	defer rows.Close()

	if *out == "" || *out == "-" {
		summary, err := e.streamExport(c, detail, *format, rows, e.stdout)
		if err != nil {
			return e.fail(err)
		}
		fmt.Fprintln(e.stderr, summary)
		return exitOK
	}
	w, err := os.Create(*out)
	if err != nil {
		return e.fail(err)
	}
	summary, runErr := e.streamExport(c, detail, *format, rows, w)
	closeErr := w.Close()
	if runErr == nil {
		runErr = closeErr
	}
	if runErr != nil {
		// Partial exports are removed, never left looking complete.
		os.Remove(*out)
		return e.fail(runErr)
	}
	fmt.Fprintf(e.stdout, "%s to %s\n", summary, *out)
	return exitOK
}

// streamExport feeds raw rows into the shared streaming exporter
// and returns a one-line summary. Removing a partial output file on
// failure is the caller's job (after closing it — Windows cannot
// delete an open file).
func (e *env) streamExport(c *conn, detail model.TableDetail,
	format string, rows interface {
		Next() bool
		Scan(...any) error
		Err() error
	}, w interface{ Write([]byte) (int, error) }) (string, error) {

	stream, err := export.New(w, format, c.dialect, detail.Table.Name, detail.Columns)
	if err != nil {
		return "", err
	}
	raw := make([]any, len(detail.Columns))
	ptrs := make([]any, len(detail.Columns))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	var runErr error
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			runErr = err
			break
		}
		if err := stream.WriteRow(raw); err != nil {
			runErr = err
			break
		}
	}
	if runErr == nil {
		runErr = rows.Err()
	}
	if runErr == nil {
		runErr = stream.Close()
	} else {
		_ = stream.Flush()
	}
	if runErr != nil {
		return "", runErr
	}
	return fmt.Sprintf("Exported %d rows from %s (%s, %d bytes)",
		stream.Rows(), detail.Table.Name, format, stream.Bytes()), nil
}

// --- schema-doc ---

func (e *env) cmdSchemaDoc(args []string) int {
	usage := commandHelpText["schema-doc"]
	cf := e.newFlags("schema-doc")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	format := cf.fs.String("format", "md", "md|html")
	out := cf.fs.String("out", "", "output file (default: stdout)")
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
	if *format != "md" && *format != "html" && *format != "markdown" {
		return e.fail(usageErr("--format must be md or html\n%s", usage))
	}
	p, err := e.resolveProfile(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	c, err := e.connectSQL(p)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tables, err := c.schema.Tables(ctx)
	if err != nil {
		return e.fail(err)
	}
	sort.Slice(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })
	if len(tables) > 1000 {
		tables = tables[:1000]
	}
	details := make([]model.TableDetail, 0, len(tables))
	for _, t := range tables {
		detail, err := c.schema.Describe(ctx, t.Name)
		if err != nil {
			return e.fail(err)
		}
		details = append(details, detail)
	}
	erdSVG := ""
	if *format == "html" {
		if data, err := compare.ERD(ctx, c.schema); err == nil {
			erdSVG = power.ERDSVG(data, false).SVG
		}
	}
	title := p.Name
	if title == "" {
		title = "Database schema"
	}
	doc, err := phase9.GenerateSchemaDoc(title+" schema", details, *format, erdSVG, time.Now())
	if err != nil {
		return e.fail(err)
	}
	summary := fmt.Sprintf("Wrote %s schema doc for %d tables/views (%d bytes)",
		doc.Format, doc.TableCount, len(doc.Content))
	if *out != "" && *out != "-" {
		summary += " to " + *out
	}
	if err := e.writeOut(*out, doc.Content, summary); err != nil {
		return e.fail(err)
	}
	return exitOK
}

// --- diff ---

func (e *env) cmdDiff(args []string) int {
	usage := e.usage("diff")
	cf := e.newFlags("diff")
	refA := cf.fs.String("profile-a", "", "source profile id or name")
	refB := cf.fs.String("profile-b", "", "target profile id or name")
	table := cf.fs.String("table", "", "table to compare")
	format := cf.fs.String("format", "table", "table|json")
	limit := cf.fs.Int("limit", 50000, "max rows scanned per side")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q\n%s", pos[0], usage))
	}
	if strings.TrimSpace(*refA) == "" || strings.TrimSpace(*refB) == "" {
		return e.fail(usageErr("--profile-a and --profile-b are required\n%s", usage))
	}
	if strings.TrimSpace(*table) == "" {
		return e.fail(usageErr("--table is required\n%s", usage))
	}
	if *format != "table" && *format != "json" {
		return e.fail(usageErr("--format must be table or json\n%s", usage))
	}
	if *limit <= 0 {
		return e.fail(usageErr("--limit must be positive\n%s", usage))
	}
	pA, err := e.resolveProfile(*refA)
	if err != nil {
		return e.fail(err)
	}
	pB, err := e.resolveProfile(*refB)
	if err != nil {
		return e.fail(err)
	}
	cA, err := e.connectSQL(pA)
	if err != nil {
		return e.fail(err)
	}
	defer cA.close()
	cB, err := e.connectSQL(pB)
	if err != nil {
		return e.fail(err)
	}
	defer cB.close()

	ctx := context.Background()
	detailA, err := cA.schema.Describe(ctx, *table)
	if err != nil {
		return e.fail(err)
	}
	detailB, err := cB.schema.Describe(ctx, *table)
	if err != nil {
		return e.fail(err)
	}
	if len(detailA.KeyColumns) == 0 {
		return e.fail(fmt.Errorf(
			"data diff needs a primary/unique key on table %q (profile %q)", *table, pA.Name))
	}
	for _, key := range detailA.KeyColumns {
		found := false
		for _, col := range detailB.Columns {
			if strings.EqualFold(col.Name, key) {
				found = true
				break
			}
		}
		if !found {
			return e.fail(fmt.Errorf(
				"key column %q missing in table %q on profile %q", key, *table, pB.Name))
		}
	}
	rowsA, truncA, err := fetchDiffRows(ctx, cA, detailA, *limit)
	if err != nil {
		return e.fail(err)
	}
	rowsB, truncB, err := fetchDiffRows(ctx, cB, detailB, *limit)
	if err != nil {
		return e.fail(err)
	}
	cols := commonColumns(detailA, detailB)
	res := power.DiffRows(cols, detailA.KeyColumns,
		projectRows(detailA, rowsA, cols), projectRows(detailB, rowsB, cols), 0)
	res.Truncated = truncA || truncB

	if *format == "json" {
		err := writeJSON(e.stdout, map[string]any{
			"table": *table, "profileA": pA.Name, "profileB": pB.Name,
			"keyColumns": detailA.KeyColumns, "columns": cols,
			"onlyInA": res.Added, "onlyInB": res.Removed,
			"changed": res.Changed, "unchanged": res.Unchanged,
			"scannedA": res.SourceScanned, "scannedB": res.TargetScanned,
			"truncated": res.Truncated,
		})
		if err != nil {
			return e.fail(err)
		}
		return exitOK
	}
	fmt.Fprintf(e.stdout, "Diff %s: %s (A) vs %s (B), key %s\n",
		*table, pA.Name, pB.Name, strings.Join(detailA.KeyColumns, ", "))
	writeTable(e.stdout, []string{"", "COUNT"}, [][]string{
		{"only in A", strconv.Itoa(res.Added)},
		{"only in B", strconv.Itoa(res.Removed)},
		{"changed", strconv.Itoa(res.Changed)},
		{"unchanged", strconv.Itoa(res.Unchanged)},
		{"scanned A / B", fmt.Sprintf("%d / %d", res.SourceScanned, res.TargetScanned)},
	})
	if res.Truncated {
		fmt.Fprintf(e.stdout, "Note: scan truncated at --limit %d rows per side; counts cover scanned rows only.\n", *limit)
	}
	return exitOK
}

// fetchDiffRows mirrors the desktop data-diff scan: key-ordered,
// capped at limit+1 to detect truncation, read-only.
func fetchDiffRows(ctx context.Context, c *conn, detail model.TableDetail,
	limit int) ([][]model.Cell, bool, error) {
	cols := make([]string, len(detail.Columns))
	for i, col := range detail.Columns {
		cols[i] = c.dialect.QuoteIdent(col.Name)
	}
	order := ""
	if len(detail.KeyColumns) > 0 {
		keys := make([]string, len(detail.KeyColumns))
		for i, k := range detail.KeyColumns {
			keys[i] = c.dialect.QuoteIdent(k)
		}
		order = " ORDER BY " + strings.Join(keys, ", ")
	}
	sqlText := fmt.Sprintf("SELECT %s FROM %s%s%s",
		strings.Join(cols, ", "), c.dialect.QuoteIdent(detail.Table.Name), order,
		drivers.LimitSuffix(c.dialect, limit+1, order != ""))
	res, err := query.RunQueryCap(ctx, c.db, c.dialect, sqlText, true, 5*time.Minute, limit+1)
	if err != nil {
		return nil, false, err
	}
	truncated := len(res.Rows) > limit
	if truncated {
		res.Rows = res.Rows[:limit]
	}
	return res.Rows, truncated, nil
}

func commonColumns(a, b model.TableDetail) []string {
	inB := map[string]bool{}
	for _, c := range b.Columns {
		inB[strings.ToLower(c.Name)] = true
	}
	var out []string
	for _, c := range a.Columns {
		if inB[strings.ToLower(c.Name)] {
			out = append(out, c.Name)
		}
	}
	return out
}

func projectRows(detail model.TableDetail, rows [][]model.Cell, cols []string) [][]model.Cell {
	idx := map[string]int{}
	for i, c := range detail.Columns {
		idx[strings.ToLower(c.Name)] = i
	}
	out := make([][]model.Cell, len(rows))
	for r, row := range rows {
		nr := make([]model.Cell, len(cols))
		for i, c := range cols {
			nr[i] = row[idx[strings.ToLower(c)]]
		}
		out[r] = nr
	}
	return out
}

// --- search ---

func (e *env) cmdSearch(args []string) int {
	usage := e.usage("search")
	cf := e.newFlags("search")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	format := cf.fs.String("format", "table", "table|json")
	limit := cf.fs.Int("limit", 20, "max hits per table (max 100)")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	if *format != "table" && *format != "json" {
		return e.fail(usageErr("--format must be table or json\n%s", usage))
	}
	if *limit <= 0 {
		return e.fail(usageErr("--limit must be positive\n%s", usage))
	}
	term := strings.Join(pos, " ")
	if strings.TrimSpace(term) == "" {
		return e.fail(usageErr("search term is required\n%s", usage))
	}
	p, err := e.resolveProfile(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	c, err := e.connectSQL(p)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := phase9.GlobalSearch(ctx, c.db, c.dialect, c.schema, term, *limit)
	if err != nil {
		return e.fail(err)
	}
	if *format == "json" {
		if err := writeJSON(e.stdout, res); err != nil {
			return e.fail(err)
		}
		return exitOK
	}
	fmt.Fprintf(e.stdout, "%d hits for %q in %d tables (%d tables scanned, %d columns, %d ms)\n",
		res.TotalHits, res.Term, len(res.Tables), res.TablesScanned, res.ColumnsScanned, res.DurationMs)
	for _, t := range res.Tables {
		fmt.Fprintf(e.stdout, "\n%s (%d hits%s)\n", t.Table, len(t.Hits),
			map[bool]string{true: ", truncated", false: ""}[t.Truncated])
		rows := make([][]string, len(t.Hits))
		for i, hit := range t.Hits {
			key := "-"
			if len(hit.RowKey) > 0 {
				parts := make([]string, len(hit.RowKey))
				for j, kv := range hit.RowKey {
					parts[j] = kv.Column + "=" + kv.Value.Value
				}
				key = strings.Join(parts, ", ")
			}
			rows[i] = []string{hit.Column, key, hit.Value}
		}
		writeTable(e.stdout, []string{"COLUMN", "KEY", "VALUE"}, rows)
	}
	if res.Truncated {
		fmt.Fprintln(e.stdout, "Note: results truncated by search caps (200 tables / 50 text columns / 500 hits).")
	}
	return exitOK
}

// --- quality ---

func (e *env) cmdQuality(args []string) int {
	usage := e.usage("quality")
	cf := e.newFlags("quality")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	table := cf.fs.String("table", "", "table to check")
	format := cf.fs.String("format", "table", "table|json|csv")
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
	if strings.TrimSpace(*table) == "" {
		return e.fail(usageErr("--table is required\n%s", usage))
	}
	switch *format {
	case "table", "json", "csv":
	default:
		return e.fail(usageErr("--format must be table, json or csv\n%s", usage))
	}
	p, err := e.resolveProfile(*profileRef)
	if err != nil {
		return e.fail(err)
	}
	c, err := e.connectSQL(p)
	if err != nil {
		return e.fail(err)
	}
	defer c.close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	detail, err := c.schema.Describe(ctx, *table)
	if err != nil {
		return e.fail(err)
	}
	report, err := phase9.RunQualityChecks(ctx, c.db, c.dialect, detail)
	if err != nil {
		return e.fail(err)
	}
	switch *format {
	case "json", "csv":
		text, err := phase9.QualityReportText(report, *format)
		if err != nil {
			return e.fail(err)
		}
		fmt.Fprintln(e.stdout, text)
		return exitOK
	}
	fmt.Fprintf(e.stdout, "Quality: %s — %d rows, %d duplicate groups (%d extra rows), %d ms\n",
		report.Table, report.RowCount, report.DuplicateGroups, report.DuplicateRows, report.DurationMs)
	rows := make([][]string, len(report.Columns))
	for i, col := range report.Columns {
		invalid := "-"
		if col.InvalidCount >= 0 {
			invalid = fmt.Sprintf("%d/%d %s", col.InvalidCount, col.SampledCount, col.PatternKind)
		}
		rows[i] = []string{
			col.Column, col.Type,
			fmt.Sprintf("%d (%.1f%%)", col.NullCount, col.NullPct),
			strconv.FormatInt(col.EmptyCount, 10),
			invalid,
			strings.Join(col.Flags, ","),
		}
	}
	writeTable(e.stdout,
		[]string{"COLUMN", "TYPE", "NULLS", "EMPTY", "INVALID", "FLAGS"}, rows)
	for _, o := range report.Orphans {
		fmt.Fprintf(e.stdout, "FK %s -> %s.%s: %d orphans of %d checked\n",
			o.FromColumn, o.ToTable, o.ToColumn, o.Orphans, o.Checked)
	}
	return exitOK
}
