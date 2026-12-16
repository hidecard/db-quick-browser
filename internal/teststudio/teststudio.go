// Package teststudio is the Testing Studio engine (Phase 10,
// docs/STUDIO_SPEC.md §4.12): saved suites of schema, constraint/FK,
// duplicate, null, integrity, custom SQL assertion and migration
// tests, plus HTML/JSON reports.
//
// Safety: SQL assertions must classify as a single read-only SELECT
// (drivers.Classify + multi-statement refusal) and are refused —
// never executed — otherwise. Migration tests run only on a scratch
// in-memory SQLite database, never on the connected database. Seed
// generation reuses internal/fakedata (preview + confirm insert,
// deterministic seed, Myanmar names).
package teststudio

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

// ValidateSuite checks a suite definition before save/run.
func ValidateSuite(s model.TestSuite) error {
	if strings.TrimSpace(s.Name) == "" {
		return model.NewError("invalid_suite", "Test suite name is required", "", false)
	}
	for _, t := range s.Tests {
		if strings.TrimSpace(t.Name) == "" {
			return model.NewError("invalid_suite", "Every test needs a name", "", false)
		}
		switch t.Kind {
		case "schema", "constraint", "duplicates", "nulls", "integrity":
			if strings.TrimSpace(t.Table) == "" {
				return model.NewError("invalid_suite", "Test "+t.Name+" needs a table", "", false)
			}
		case "sql":
			if strings.TrimSpace(t.SQL) == "" {
				return model.NewError("invalid_suite", "SQL assertion "+t.Name+" needs SQL", "", false)
			}
		case "migration":
			if strings.TrimSpace(t.SQL) == "" {
				return model.NewError("invalid_suite", "Migration test "+t.Name+" needs up SQL", "", false)
			}
		default:
			return model.NewError("invalid_suite",
				"Unknown test kind "+t.Kind+" (use schema, constraint, duplicates, nulls, integrity, sql or migration)", "", false)
		}
	}
	for _, seed := range s.Seeds {
		if strings.TrimSpace(seed.Table) == "" || seed.Count <= 0 {
			return model.NewError("invalid_suite", "Seed profile "+seed.Name+" needs a table and a positive count", "", false)
		}
	}
	return nil
}

// AssertReadOnly refuses anything that is not one read-only SELECT.
// It is the classifier gate for custom SQL assertions.
func AssertReadOnly(d drivers.Dialect, sqlText string) error {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sqlText), ";"))
	if strings.Contains(trimmed, ";") {
		return model.NewError("read_only",
			"SQL assertions must be a single read-only SELECT (multiple statements refused)", "", false)
	}
	kind := d.Classify(sqlText)
	if kind != drivers.KindSelect {
		return model.NewError("read_only",
			"SQL assertions run read-only — statement kind is "+string(kind)+", refused and not executed", "", false)
	}
	return nil
}

// RunSuite executes every enabled test against db. Disabled tests
// report skip. A test that cannot run reports error (distinct from
// fail: the check itself broke, not the data).
func RunSuite(ctx context.Context, suite model.TestSuite, db *sql.DB, d drivers.Dialect, profileName string) model.TestReport {
	start := time.Now()
	report := model.TestReport{
		SuiteID: suite.ID, Suite: suite.Name, Profile: profileName,
		Results: []model.TestCaseResult{}, StartedAt: start.UTC().Format(time.RFC3339),
	}
	for _, test := range suite.Tests {
		if !test.Enabled {
			report.Results = append(report.Results, model.TestCaseResult{
				Name: test.Name, Kind: test.Kind, Status: "skip", Detail: "Disabled",
			})
			report.Skipped++
			continue
		}
		testStart := time.Now()
		status, detail := runOne(ctx, test, db, d)
		report.Results = append(report.Results, model.TestCaseResult{
			Name: test.Name, Kind: test.Kind, Status: status, Detail: detail,
			DurationMs: time.Since(testStart).Milliseconds(),
		})
		switch status {
		case "pass":
			report.Passed++
		case "fail":
			report.Failed++
		case "skip":
			report.Skipped++
		default:
			report.Errors++
		}
	}
	report.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	report.DurationMs = time.Since(start).Milliseconds()
	return report
}

func runOne(ctx context.Context, t model.TestCase, db *sql.DB, d drivers.Dialect) (string, string) {
	switch t.Kind {
	case "schema":
		return checkSchema(ctx, t, db, d)
	case "constraint":
		return checkConstraint(ctx, t, db, d)
	case "duplicates":
		return checkDuplicates(ctx, t, db, d)
	case "nulls":
		return checkNulls(ctx, t, db, d)
	case "integrity":
		return checkIntegrity(ctx, t, db, d)
	case "sql":
		return checkSQLAssertion(ctx, t, db, d)
	case "migration":
		return checkMigration(t)
	}
	return "error", "Unknown test kind " + t.Kind
}

func tableColumns(ctx context.Context, db *sql.DB, d drivers.Dialect, table string) ([]model.ColumnInfo, error) {
	cols, err := d.ListColumns(ctx, db, table)
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("table %s not found or has no columns", table)
	}
	return cols, nil
}

func checkSchema(ctx context.Context, t model.TestCase, db *sql.DB, d drivers.Dialect) (string, string) {
	cols, err := tableColumns(ctx, db, d, t.Table)
	if err != nil {
		return "fail", err.Error()
	}
	byName := map[string]model.ColumnInfo{}
	hasPK := false
	for _, c := range cols {
		byName[strings.ToLower(c.Name)] = c
		if c.PK {
			hasPK = true
		}
	}
	problems := []string{}
	for _, want := range t.Columns {
		name, typ, _ := strings.Cut(want, ":")
		col, ok := byName[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			problems = append(problems, "missing column "+strings.TrimSpace(name))
			continue
		}
		if typ != "" && !strings.Contains(strings.ToUpper(col.Type), strings.ToUpper(strings.TrimSpace(typ))) {
			problems = append(problems, fmt.Sprintf("column %s type is %s, expected containing %s", col.Name, col.Type, strings.TrimSpace(typ)))
		}
	}
	if len(t.Columns) == 0 && !hasPK {
		problems = append(problems, "table has no primary key")
	}
	if len(problems) > 0 {
		return "fail", strings.Join(problems, "; ")
	}
	return "pass", fmt.Sprintf("Table %s exists with %d column(s)%s", t.Table, len(cols),
		map[bool]string{true: ", primary key present", false: ""}[hasPK])
}

func countQuery(ctx context.Context, db *sql.DB, query string, args ...any) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

func checkConstraint(ctx context.Context, t model.TestCase, db *sql.DB, d drivers.Dialect) (string, string) {
	fks, err := d.ListForeignKeys(ctx, db, t.Table)
	if err != nil {
		return "error", err.Error()
	}
	indexes, err := d.ListIndexes(ctx, db, t.Table)
	if err != nil {
		return "error", err.Error()
	}
	problems := []string{}
	details := []string{}
	for _, fk := range fks {
		orphans, err := countQuery(ctx, db,
			"SELECT COUNT(*) FROM "+d.QuoteIdent(t.Table)+" c LEFT JOIN "+d.QuoteIdent(fk.ToTable)+
				" p ON c."+d.QuoteIdent(fk.FromColumn)+" = p."+d.QuoteIdent(fk.ToColumn)+
				" WHERE c."+d.QuoteIdent(fk.FromColumn)+" IS NOT NULL AND p."+d.QuoteIdent(fk.ToColumn)+" IS NULL")
		if err != nil {
			return "error", "FK check " + fk.FromColumn + ": " + err.Error()
		}
		if orphans > 0 {
			problems = append(problems, fmt.Sprintf("%d orphan row(s) in %s -> %s.%s", orphans, fk.FromColumn, fk.ToTable, fk.ToColumn))
		} else {
			details = append(details, fk.FromColumn+" -> "+fk.ToTable+"."+fk.ToColumn+" ok")
		}
	}
	for _, idx := range indexes {
		if !idx.Unique || len(idx.Columns) == 0 {
			continue
		}
		cols := make([]string, len(idx.Columns))
		for i, c := range idx.Columns {
			cols[i] = d.QuoteIdent(c)
		}
		dupes, err := countQuery(ctx, db,
			"SELECT COUNT(*) FROM (SELECT "+strings.Join(cols, ", ")+" FROM "+d.QuoteIdent(t.Table)+
				" GROUP BY "+strings.Join(cols, ", ")+" HAVING COUNT(*) > 1) dup")
		if err != nil {
			// Some dialects need an alias form; report honestly.
			details = append(details, "unique index "+idx.Name+" not checked ("+err.Error()+")")
			continue
		}
		if dupes > 0 {
			problems = append(problems, fmt.Sprintf("%d duplicate group(s) violate unique index %s", dupes, idx.Name))
		}
	}
	if len(fks) == 0 && len(details) == 0 {
		return "skip", "Table " + t.Table + " has no foreign keys to validate"
	}
	if len(problems) > 0 {
		return "fail", strings.Join(problems, "; ")
	}
	return "pass", "Constraints hold: " + strings.Join(details, "; ")
}

func checkDuplicates(ctx context.Context, t model.TestCase, db *sql.DB, d drivers.Dialect) (string, string) {
	cols := t.Columns
	if len(cols) == 0 {
		all, err := tableColumns(ctx, db, d, t.Table)
		if err != nil {
			return "error", err.Error()
		}
		for _, c := range all {
			if c.PK {
				cols = append(cols, c.Name)
			}
		}
		if len(cols) == 0 {
			return "skip", "No columns given and table has no primary key to check"
		}
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = d.QuoteIdent(strings.TrimSpace(c))
	}
	dupes, err := countQuery(ctx, db,
		"SELECT COUNT(*) FROM (SELECT "+strings.Join(quoted, ", ")+" FROM "+d.QuoteIdent(t.Table)+
			" GROUP BY "+strings.Join(quoted, ", ")+" HAVING COUNT(*) > 1) dup")
	if err != nil {
		return "error", err.Error()
	}
	if dupes > 0 {
		return "fail", fmt.Sprintf("%d duplicate group(s) on (%s)", dupes, strings.Join(cols, ", "))
	}
	return "pass", "No duplicates on (" + strings.Join(cols, ", ") + ")"
}

func checkNulls(ctx context.Context, t model.TestCase, db *sql.DB, d drivers.Dialect) (string, string) {
	cols := t.Columns
	if len(cols) == 0 {
		all, err := tableColumns(ctx, db, d, t.Table)
		if err != nil {
			return "error", err.Error()
		}
		for _, c := range all {
			if c.NotNull || c.PK {
				cols = append(cols, c.Name)
			}
		}
		if len(cols) == 0 {
			return "skip", "No NOT NULL columns to validate"
		}
	}
	problems := []string{}
	for _, c := range cols {
		n, err := countQuery(ctx, db,
			"SELECT COUNT(*) FROM "+d.QuoteIdent(t.Table)+" WHERE "+d.QuoteIdent(strings.TrimSpace(c))+" IS NULL")
		if err != nil {
			return "error", err.Error()
		}
		if n > 0 {
			problems = append(problems, fmt.Sprintf("%s has %d NULL row(s)", c, n))
		}
	}
	if len(problems) > 0 {
		return "fail", strings.Join(problems, "; ")
	}
	return "pass", "No NULLs in " + strings.Join(cols, ", ")
}

func checkIntegrity(ctx context.Context, t model.TestCase, db *sql.DB, d drivers.Dialect) (string, string) {
	n, err := countQuery(ctx, db, "SELECT COUNT(*) FROM "+d.QuoteIdent(t.Table))
	if err != nil {
		return "error", err.Error()
	}
	problems := []string{}
	if t.MinRows > 0 && n < t.MinRows {
		problems = append(problems, fmt.Sprintf("row count %d is below minimum %d", n, t.MinRows))
	}
	if t.MaxRows > 0 && n > t.MaxRows {
		problems = append(problems, fmt.Sprintf("row count %d exceeds maximum %d", n, t.MaxRows))
	}
	// FK integrity is part of data integrity.
	if status, detail := checkConstraint(ctx, t, db, d); status == "fail" {
		problems = append(problems, detail)
	} else if status == "error" {
		return "error", detail
	}
	if len(problems) > 0 {
		return "fail", strings.Join(problems, "; ")
	}
	return "pass", fmt.Sprintf("Table %s holds %d row(s); integrity checks pass", t.Table, n)
}

func checkSQLAssertion(ctx context.Context, t model.TestCase, db *sql.DB, d drivers.Dialect) (string, string) {
	if err := AssertReadOnly(d, t.SQL); err != nil {
		return "error", err.Error()
	}
	rows, err := db.QueryContext(ctx, t.SQL)
	if err != nil {
		return "error", err.Error()
	}
	defer rows.Close()
	count := 0
	scalar := ""
	for rows.Next() {
		cols, _ := rows.Columns()
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "error", err.Error()
		}
		if count == 0 && len(raw) > 0 {
			scalar = scalarText(raw[0])
		}
		count++
		if count > 100000 {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return "error", err.Error()
	}
	expect := strings.TrimSpace(t.Expect)
	switch {
	case expect == "" || expect == "truthy":
		if count > 0 && isTruthy(scalar) {
			return "pass", "Assertion is truthy (" + scalar + ")"
		}
		return "fail", fmt.Sprintf("Assertion is not truthy (first value %q, %d row(s))", scalar, count)
	case expect == "no-error":
		return "pass", fmt.Sprintf("Query ok, %d row(s)", count)
	case strings.HasPrefix(expect, "rows="):
		want, _ := strconv.Atoi(strings.TrimPrefix(expect, "rows="))
		if count == want {
			return "pass", fmt.Sprintf("%d row(s) as expected", count)
		}
		return "fail", fmt.Sprintf("Expected %d row(s), got %d", want, count)
	case strings.HasPrefix(expect, "rows>="):
		want, _ := strconv.Atoi(strings.TrimPrefix(expect, "rows>="))
		if count >= want {
			return "pass", fmt.Sprintf("%d row(s) >= %d", count, want)
		}
		return "fail", fmt.Sprintf("Expected at least %d row(s), got %d", want, count)
	case strings.HasPrefix(expect, "rows<="):
		want, _ := strconv.Atoi(strings.TrimPrefix(expect, "rows<="))
		if count <= want {
			return "pass", fmt.Sprintf("%d row(s) <= %d", count, want)
		}
		return "fail", fmt.Sprintf("Expected at most %d row(s), got %d", want, count)
	case strings.HasPrefix(expect, "scalar="):
		want := strings.TrimPrefix(expect, "scalar=")
		if scalar == want {
			return "pass", "Scalar is " + scalar
		}
		return "fail", fmt.Sprintf("Expected scalar %q, got %q", want, scalar)
	}
	return "error", "Unknown expect " + strconv.Quote(expect) + " (use truthy, no-error, rows=N, rows>=N, rows<=N or scalar=value)"
}

func scalarText(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", val)
	}
}

func isTruthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "0", "false", "f", "no", "null":
		return false
	}
	return true
}

// checkMigration applies up (then down) SQL on a scratch in-memory
// SQLite database and verifies the schema change and its reversal.
// It never touches the connected database; non-SQLite DDL that the
// scratch engine cannot parse reports error honestly.
func checkMigration(t model.TestCase) (string, string) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return "error", err.Error()
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	before, err := scratchTables(db)
	if err != nil {
		return "error", err.Error()
	}
	if err := execScript(db, t.SQL); err != nil {
		return "fail", "Up migration failed on scratch SQLite: " + err.Error()
	}
	afterUp, err := scratchTables(db)
	if err != nil {
		return "error", err.Error()
	}
	detail := fmt.Sprintf("Up applied on scratch SQLite (%d table(s) before, %d after)", len(before), len(afterUp))
	if strings.TrimSpace(t.DownSQL) == "" {
		return "pass", detail + "; no down SQL given"
	}
	if err := execScript(db, t.DownSQL); err != nil {
		return "fail", detail + "; down migration failed: " + err.Error()
	}
	afterDown, err := scratchTables(db)
	if err != nil {
		return "error", err.Error()
	}
	if len(afterDown) != len(before) {
		return "fail", fmt.Sprintf("%s; down left %d table(s), expected back to %d", detail, len(afterDown), len(before))
	}
	return "pass", detail + "; down reversed it cleanly"
}

func scratchTables(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// execScript runs ;-separated statements (scratch DB only).
func execScript(db *sql.DB, script string) error {
	for _, stmt := range splitScript(script) {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func splitScript(script string) []string {
	out := []string{}
	start := 0
	inString := byte(0)
	for i := 0; i < len(script); i++ {
		c := script[i]
		if inString != 0 {
			if c == inString {
				if i+1 < len(script) && script[i+1] == inString {
					i++
					continue
				}
				inString = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			inString = c
		case ';':
			out = append(out, script[start:i])
			start = i + 1
		}
	}
	out = append(out, script[start:])
	return out
}

// ReportJSON renders a report for export / CI.
func ReportJSON(report model.TestReport) (string, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	return string(data), err
}

// ReportHTML renders a standalone, escaped HTML report.
func ReportHTML(report model.TestReport) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<title>Test report — " + html.EscapeString(report.Suite) + "</title>")
	b.WriteString("<style>body{font-family:system-ui,sans-serif;margin:2rem;color:#1a2230}" +
		"table{border-collapse:collapse;width:100%}th,td{border:1px solid #d5dbe3;padding:.4rem .6rem;text-align:left}" +
		".pass{color:#1a7f37}.fail{color:#d1242f}.skip{color:#5b6b7f}.error{color:#9a6700}</style></head><body>")
	b.WriteString("<h1>Test report — " + html.EscapeString(report.Suite) + "</h1>")
	b.WriteString(fmt.Sprintf("<p>Profile: %s · Started: %s · Duration: %d ms<br>Passed %d · Failed %d · Skipped %d · Errors %d</p>",
		html.EscapeString(report.Profile), html.EscapeString(report.StartedAt), report.DurationMs,
		report.Passed, report.Failed, report.Skipped, report.Errors))
	b.WriteString("<table><thead><tr><th>Status</th><th>Test</th><th>Kind</th><th>Detail</th><th>Time</th></tr></thead><tbody>")
	for _, r := range report.Results {
		b.WriteString("<tr><td class=\"" + html.EscapeString(r.Status) + "\">" + html.EscapeString(strings.ToUpper(r.Status)) +
			"</td><td>" + html.EscapeString(r.Name) + "</td><td>" + html.EscapeString(r.Kind) +
			"</td><td>" + html.EscapeString(r.Detail) + "</td><td>" + strconv.FormatInt(r.DurationMs, 10) + " ms</td></tr>")
	}
	b.WriteString("</tbody></table></body></html>\n")
	return b.String()
}

// ExportJSON renders a suite definition for a project folder.
func ExportJSON(s model.TestSuite) (string, error) {
	s.ID = 0
	data, err := json.MarshalIndent(s, "", "  ")
	return string(data), err
}

// ParseJSON loads a suite definition from project JSON. It also
// accepts the older CLI shape {tests:[{name,sql,expect}]} by mapping
// those entries to SQL assertion tests.
func ParseJSON(text string) (model.TestSuite, error) {
	var suite model.TestSuite
	if err := json.Unmarshal([]byte(text), &suite); err != nil {
		return suite, model.NewError("invalid_suite", "Test suite file is not valid JSON", err.Error(), false)
	}
	for i, t := range suite.Tests {
		if t.Kind == "" && t.SQL != "" {
			suite.Tests[i].Kind = "sql"
			suite.Tests[i].Enabled = true
		}
	}
	suite.ID = 0
	if suite.Name == "" {
		suite.Name = "Imported suite"
	}
	return suite, ValidateSuite(suite)
}
