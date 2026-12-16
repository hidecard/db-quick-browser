// Package migrations is the Studio Phase 5/6 engine: it turns a
// schema diff (internal/compare) into an ordered, versioned
// migration plan with up/down statements, honest irreversible /
// manual marking, destructive warnings, SHA-256 checksum, and a
// statement executor whose rollback promises match the driver
// DDL-transaction support matrix. Nothing here runs without the
// app layer's read-only / typed-confirm / audit gates.
package migrations

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// SupportMatrix is the driver DDL-transaction honesty matrix shown
// in the UI (spec §4.8 / Appendix A).
func SupportMatrix() []model.DriverSupport {
	return []model.DriverSupport{
		{Driver: "postgres", Label: "PostgreSQL", Mode: "transactional",
			Note: "DDL runs in one transaction; a failure rolls the whole migration back."},
		{Driver: "sqlite", Label: "SQLite", Mode: "transactional",
			Note: "DDL runs in one transaction; a failure rolls the whole migration back. Column type/nullability changes cannot be generated (table rebuild is manual)."},
		{Driver: "mysql", Label: "MySQL / MariaDB", Mode: "implicit-commit",
			Note: "DDL causes an implicit commit. Statements before a failure stay applied; recovery is the down migration or the checkpoint, never a promised atomic rollback."},
		{Driver: "oracle", Label: "Oracle", Mode: "implicit-commit",
			Note: "DDL causes an implicit commit. Statements before a failure stay applied; recovery is the down migration or the checkpoint."},
		{Driver: "sqlserver", Label: "SQL Server", Mode: "partial",
			Note: "Most DDL is transactional, some statements implicitly commit. The migration runs in a transaction and the verify re-diff is the source of truth after any failure."},
	}
}

// SupportFor returns the matrix row for a driver (unknown drivers
// get the cautious implicit-commit row).
func SupportFor(driver string) model.DriverSupport {
	for _, row := range SupportMatrix() {
		if row.Driver == driver {
			return row
		}
	}
	return model.DriverSupport{Driver: driver, Label: driver, Mode: "implicit-commit",
		Note: "Unknown driver: atomic DDL rollback is not promised."}
}

// Transactional reports whether the executor wraps statements in a
// transaction for this driver.
func Transactional(driver string) bool {
	mode := SupportFor(driver).Mode
	return mode == "transactional" || mode == "partial"
}

// Checksum is the SHA-256 of the canonical migration content.
// Any edit to version, name, up or down changes it; execution
// refuses a stored migration whose checksum no longer matches.
func Checksum(version, name, upSQL, downSQL string) string {
	sum := sha256.Sum256([]byte(version + "\n" + name + "\n-- up --\n" + upSQL + "\n-- down --\n" + downSQL))
	return hex.EncodeToString(sum[:])
}

// Slug renders a migration name for version/file naming.
func Slug(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "schema_sync"
	}
	return out
}

// Version builds a sortable version stamp for a new migration.
func Version(name string, now time.Time) string {
	return now.UTC().Format("20060102150405") + "_" + Slug(name)
}

func detailMap(details []model.TableDetail) map[string]model.TableDetail {
	out := map[string]model.TableDetail{}
	for _, d := range details {
		out[strings.ToLower(d.Table.Name)] = d
	}
	return out
}

func columnOf(detail model.TableDetail, name string) (model.ColumnInfo, bool) {
	for _, c := range detail.Columns {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return model.ColumnInfo{}, false
}

// topoTables orders added tables so FK-referenced tables come first
// (dependencies outside the added set already exist on the target).
// Cycles fall back to alphabetical order with a warning upstream.
func topoTables(names []string, details map[string]model.TableDetail) []string {
	inSet := map[string]bool{}
	for _, n := range names {
		inSet[strings.ToLower(n)] = true
	}
	var order []string
	done := map[string]bool{}
	var visit func(name string, stack map[string]bool)
	visit = func(name string, stack map[string]bool) {
		key := strings.ToLower(name)
		if done[key] || stack[key] {
			return
		}
		stack[key] = true
		if detail, ok := details[key]; ok {
			deps := []string{}
			for _, fk := range detail.ForeignKeys {
				if inSet[strings.ToLower(fk.ToTable)] && !strings.EqualFold(fk.ToTable, name) {
					deps = append(deps, fk.ToTable)
				}
			}
			sort.Strings(deps)
			for _, dep := range deps {
				visit(dep, stack)
			}
		}
		done[key] = true
		order = append(order, name)
	}
	sorted := append([]string{}, names...)
	sort.Strings(sorted)
	for _, n := range sorted {
		visit(n, map[string]bool{})
	}
	return order
}

func dropIndexSQL(d drivers.Dialect, table, index string) string {
	switch d.Name() {
	case "mysql", "sqlserver":
		return "DROP INDEX " + d.QuoteIdent(index) + " ON " + d.QuoteIdent(table) + ";"
	case "oracle":
		return "DROP INDEX " + d.QuoteIdent(index) + ";"
	default:
		return "DROP INDEX IF EXISTS " + d.QuoteIdent(index) + ";"
	}
}

var typeLenRe = regexp.MustCompile(`\((\d+)`)

// narrowingWarning flags likely data-loss type changes.
func narrowingWarning(from, to string) string {
	f, t := strings.ToLower(from), strings.ToLower(to)
	rank := func(s string) int {
		switch {
		case strings.Contains(s, "bigint") || strings.Contains(s, "int8"):
			return 4
		case strings.Contains(s, "int"):
			return 3
		case strings.Contains(s, "smallint"):
			return 2
		case strings.Contains(s, "tinyint"):
			return 1
		}
		return 0
	}
	if rank(f) > 0 && rank(t) > 0 && rank(t) < rank(f) {
		return fmt.Sprintf("type narrowing %s to %s can overflow existing values", from, to)
	}
	fl, tl := typeLenRe.FindStringSubmatch(f), typeLenRe.FindStringSubmatch(t)
	if fl != nil && tl != nil {
		fv, _ := strconv.Atoi(fl[1])
		tv, _ := strconv.Atoi(tl[1])
		if tv < fv && (strings.Contains(f, "char") || strings.Contains(f, "decimal") || strings.Contains(f, "numeric")) {
			return fmt.Sprintf("type narrowing %s to %s can truncate existing values", from, to)
		}
	}
	if strings.Contains(f, "text") && strings.Contains(t, "char") {
		return fmt.Sprintf("type narrowing %s to %s can truncate existing values", from, to)
	}
	return ""
}

// alterColumnSQL renders a column type/null/default change for the
// target dialect, or ok=false where it cannot be generated safely.
func alterColumnSQL(d drivers.Dialect, table string, from, to model.ColumnInfo) (stmts []string, warnings []string, ok bool) {
	q := d.QuoteIdent
	switch d.Name() {
	case "postgres":
		if !strings.EqualFold(from.Type, to.Type) {
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s;", q(table), q(to.Name), to.Type))
		}
		if from.NotNull != to.NotNull {
			if to.NotNull {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL;", q(table), q(to.Name)))
				warnings = append(warnings, "SET NOT NULL fails if existing rows contain NULL")
			} else {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL;", q(table), q(to.Name)))
			}
		}
		if from.HasDefault != to.HasDefault || from.DefaultValue != to.DefaultValue {
			if to.HasDefault && to.DefaultValue != "" {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s;", q(table), q(to.Name), to.DefaultValue))
			} else {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT;", q(table), q(to.Name)))
			}
		}
		return stmts, warnings, true
	case "mysql", "oracle":
		verb := "MODIFY COLUMN "
		if d.Name() == "oracle" {
			verb = "MODIFY ("
			return []string{"ALTER TABLE " + q(table) + " " + verb + compare.ColumnDef(d, to) + ");"}, warnings, true
		}
		return []string{"ALTER TABLE " + q(table) + " " + verb + compare.ColumnDef(d, to) + ";"}, warnings, true
	case "sqlserver":
		null := "NULL"
		if to.NotNull {
			null = "NOT NULL"
		}
		stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s %s %s;", q(table), q(to.Name), to.Type, null))
		if from.HasDefault != to.HasDefault || from.DefaultValue != to.DefaultValue {
			warnings = append(warnings, "default change not generated for SQL Server (default constraint name is not introspected); adjust manually")
		}
		return stmts, warnings, true
	default: // sqlite and unknown: table rebuild required
		return nil, nil, false
	}
}

func viewReplaceSQL(d drivers.Dialect, name, definition string) []string {
	def := strings.TrimSpace(definition)
	if def == "" {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(def), "create") {
		return []string{"DROP VIEW IF EXISTS " + d.QuoteIdent(name) + ";",
			strings.TrimSuffix(def, ";") + ";"}
	}
	return []string{"CREATE OR REPLACE VIEW " + d.QuoteIdent(name) + " AS " + strings.TrimSuffix(def, ";") + ";"}
}

func change(key, kind, table, summary string) model.PlannedChange {
	return model.PlannedChange{Key: key, Kind: kind, Table: table, Summary: summary,
		Up: []string{}, Down: []string{}, Warnings: []string{}, Reversible: true}
}

// Generate builds the ordered migration plan for source -> target,
// excluding ignored change keys. Destructive statements ARE
// generated (drop table/column) but flagged Destructive; the app
// gates execution behind typed confirmation. Changes that cannot
// be generated safely are Manual with an honest reason and no
// statements, so executing a plan never silently skips them
// without the verify re-diff still reporting them.
func Generate(sourceDetails, targetDetails []model.TableDetail,
	routinesAdded, routinesRemoved []model.RoutineInfo,
	d drivers.Dialect, name, version string, ignored []string) model.MigrationPlan {

	diff := compare.DiffDetails(sourceDetails, targetDetails, d)
	source := detailMap(sourceDetails)
	target := detailMap(targetDetails)
	ignore := map[string]bool{}
	for _, k := range ignored {
		ignore[k] = true
	}
	var changes []model.PlannedChange
	add := func(c model.PlannedChange) {
		if ignore[c.Key] {
			return
		}
		if len(c.Up) == 0 && !c.Manual {
			c.Manual = true
		}
		if c.Manual {
			c.Reversible = false
		}
		changes = append(changes, c)
	}
	q := d.QuoteIdent

	// 1. Added tables (FK dependency order), then added views.
	var addedTables, addedViews []string
	for _, n := range diff.TablesAdded {
		if source[strings.ToLower(n)].Table.Type == "view" {
			addedViews = append(addedViews, n)
		} else {
			addedTables = append(addedTables, n)
		}
	}
	for _, n := range topoTables(addedTables, source) {
		detail := source[strings.ToLower(n)]
		c := change("table:+"+n, "table-added", n, "Create table "+n)
		c.Up = append(c.Up, compare.CreateTableSQL(d, detail))
		c.Up = append(c.Up, executableOnly(compare.IndexStatements(d, detail, detail.Indexes))...)
		c.Down = []string{"DROP TABLE IF EXISTS " + q(n) + ";"}
		add(c)
	}
	for _, n := range addedViews {
		detail := source[strings.ToLower(n)]
		c := change("table:+"+n, "table-added", n, "Create view "+n)
		c.Up = viewReplaceSQL(d, n, detail.Table.SQL)
		if len(c.Up) == 0 {
			c.IrreversibleReason = "view definition is not exposed by this driver's metadata; recreate it manually"
		}
		c.Down = []string{"DROP VIEW IF EXISTS " + q(n) + ";"}
		add(c)
	}

	// 2-8. Changed tables.
	for _, td := range diff.TablesChanged {
		srcDetail := source[strings.ToLower(td.Name)]
		tgtDetail := target[strings.ToLower(td.Name)]
		if srcDetail.Table.Type == "view" || tgtDetail.Table.Type == "view" {
			// A view's columns follow its definition; column/index/FK
			// ALTERs against a view are invalid. The view-changed
			// change below is the whole story.
			if td.ViewChanged {
				c := change("view:~"+td.Name, "view-changed", td.Name,
					fmt.Sprintf("View/type changed: %s (%s to %s)", td.Name, td.TargetType, td.SourceType))
				if td.SourceType == "view" {
					c.Up = viewReplaceSQL(d, td.Name, td.SourceSQL)
				}
				if len(c.Up) == 0 {
					c.IrreversibleReason = "new definition is not exposed by this driver's metadata (or type changed table/view); recreate manually"
				} else if td.TargetType == "view" {
					c.Down = viewReplaceSQL(d, td.Name, td.TargetSQL)
					if len(c.Down) == 0 {
						c.Reversible = false
						c.IrreversibleReason = "previous view definition is not available, so down cannot restore it"
					}
				}
				add(c)
			}
			continue
		}
		for _, col := range td.ColumnsAdded {
			c := change("col:+"+td.Name+"."+col.Name, "column-added", td.Name,
				fmt.Sprintf("Add column %s.%s %s", td.Name, col.Name, col.Type))
			stmt := "ALTER TABLE " + q(td.Name) + " ADD COLUMN " + compare.ColumnDef(d, col) + ";"
			c.Up = []string{stmt}
			if col.NotNull && !col.HasDefault {
				c.Warnings = append(c.Warnings, "NOT NULL without a default fails on a non-empty table")
			}
			c.Down = []string{"ALTER TABLE " + q(td.Name) + " DROP COLUMN " + q(col.Name) + ";"}
			add(c)
		}
		for _, ch := range td.ColumnsChanged {
			c := change("col:~"+td.Name+"."+ch.Name, "column-changed", td.Name,
				fmt.Sprintf("Change column %s.%s: %s to %s", td.Name, ch.Name, ch.TargetType, ch.SourceType))
			srcCol, _ := columnOf(srcDetail, ch.Name)
			tgtCol, _ := columnOf(tgtDetail, ch.Name)
			up, warns, ok := alterColumnSQL(d, td.Name, tgtCol, srcCol)
			if !ok {
				c.IrreversibleReason = d.Name() + " cannot alter a column in place; a table rebuild is required and is not generated automatically"
			} else {
				c.Up = up
				c.Warnings = append(c.Warnings, warns...)
				down, _, downOK := alterColumnSQL(d, td.Name, srcCol, tgtCol)
				if downOK {
					c.Down = down
				} else {
					c.Reversible = false
					c.IrreversibleReason = "reverse column change cannot be generated for " + d.Name()
				}
			}
			if w := narrowingWarning(ch.TargetType, ch.SourceType); w != "" {
				c.Warnings = append(c.Warnings, w)
				c.Destructive = true
			}
			add(c)
		}
		for _, ix := range td.IndexesAdded {
			c := change("idx:+"+td.Name+"."+ix.Name, "index-added", td.Name,
				fmt.Sprintf("Create index %s on %s (%s)", ix.Name, td.Name, strings.Join(ix.Columns, ", ")))
			c.Up = executableOnly(compare.IndexStatements(d, srcDetail, []model.IndexInfo{ix}))
			if len(c.Up) == 0 {
				c.IrreversibleReason = "index has no plain columns (expression index?); recreate manually"
			}
			c.Down = []string{dropIndexSQL(d, td.Name, ix.Name)}
			add(c)
		}
		// FK additions grouped by constraint id via compare builder.
		fkStmts := compare.FKStatements(d, td.Name, td.ForeignKeysAdded)
		for i, fk := range td.ForeignKeysAdded {
			c := change(fmt.Sprintf("fk:+%s.%s->%s.%s", td.Name, fk.FromColumn, fk.ToTable, fk.ToColumn),
				"fk-added", td.Name,
				fmt.Sprintf("Add foreign key %s.%s -> %s.%s", td.Name, fk.FromColumn, fk.ToTable, fk.ToColumn))
			if d.Name() == "sqlite" {
				c.IrreversibleReason = "SQLite cannot add foreign keys to an existing table; recreate the table manually"
			} else if i < len(fkStmts) {
				c.Up = []string{fkStmts[i]}
				constraint := fmt.Sprintf("fk_%s_%s", td.Name, fk.FromColumn)
				if d.Name() == "mysql" {
					c.Down = []string{"ALTER TABLE " + q(td.Name) + " DROP FOREIGN KEY " + q(constraint) + ";"}
				} else {
					c.Down = []string{"ALTER TABLE " + q(td.Name) + " DROP CONSTRAINT " + q(constraint) + ";"}
				}
			}
			add(c)
		}
		if td.ViewChanged {
			c := change("view:~"+td.Name, "view-changed", td.Name,
				fmt.Sprintf("View/type changed: %s (%s to %s)", td.Name, td.TargetType, td.SourceType))
			if td.SourceType == "view" {
				c.Up = viewReplaceSQL(d, td.Name, td.SourceSQL)
			}
			if len(c.Up) == 0 {
				c.IrreversibleReason = "new definition is not exposed by this driver's metadata (or type changed table/view); recreate manually"
			} else if td.TargetType == "view" {
				c.Down = viewReplaceSQL(d, td.Name, td.TargetSQL)
				if len(c.Down) == 0 {
					c.Reversible = false
					c.IrreversibleReason = "previous view definition is not available, so down cannot restore it"
				}
			}
			add(c)
		}
		if td.PKChanged {
			c := change("pk:~"+td.Name, "pk-changed", td.Name,
				fmt.Sprintf("Primary key changed on %s: (%s) to (%s)", td.Name,
					strings.Join(td.TargetPK, ", "), strings.Join(td.SourcePK, ", ")))
			c.IrreversibleReason = "primary-key changes are not generated automatically (constraint name and data checks required); alter manually"
			add(c)
		}
	}

	// Routines: inventory only, bodies not introspected.
	for _, r := range routinesAdded {
		c := change("routine:+"+r.Kind+"."+r.Name, "routine-added", r.Table,
			fmt.Sprintf("Create %s %s", r.Kind, r.Name))
		c.IrreversibleReason = "routine body is not introspected; create it from source control"
		add(c)
	}
	for _, r := range routinesRemoved {
		c := change("routine:-"+r.Kind+"."+r.Name, "routine-removed", r.Table,
			fmt.Sprintf("Drop %s %s", r.Kind, r.Name))
		c.Destructive = true
		c.IrreversibleReason = "routine body is not introspected; drop/recreate manually"
		add(c)
	}

	// Destructive removals last: FKs, indexes, columns, tables.
	for _, td := range diff.TablesChanged {
		if source[strings.ToLower(td.Name)].Table.Type == "view" ||
			target[strings.ToLower(td.Name)].Table.Type == "view" {
			continue // view definition change already planned above
		}
		for _, fk := range td.ForeignKeysRemoved {
			c := change(fmt.Sprintf("fk:-%s.%s->%s.%s", td.Name, fk.FromColumn, fk.ToTable, fk.ToColumn),
				"fk-removed", td.Name,
				fmt.Sprintf("Drop foreign key %s.%s -> %s.%s", td.Name, fk.FromColumn, fk.ToTable, fk.ToColumn))
			c.IrreversibleReason = "foreign-key constraint name is not in the metadata; drop it manually by name"
			add(c)
		}
		for _, ix := range td.IndexesRemoved {
			c := change("idx:-"+td.Name+"."+ix.Name, "index-removed", td.Name,
				fmt.Sprintf("Drop index %s on %s", ix.Name, td.Name))
			c.Up = []string{dropIndexSQL(d, td.Name, ix.Name)}
			detail := target[strings.ToLower(td.Name)]
			c.Down = executableOnly(compare.IndexStatements(d, detail, []model.IndexInfo{ix}))
			if len(c.Down) == 0 {
				c.Reversible = false
				c.IrreversibleReason = "index cannot be recreated from metadata (expression index?)"
			}
			add(c)
		}
		for _, col := range td.ColumnsRemoved {
			c := change("col:-"+td.Name+"."+col.Name, "column-removed", td.Name,
				fmt.Sprintf("Drop column %s.%s (data in this column is lost)", td.Name, col.Name))
			c.Destructive = true
			c.Up = []string{"ALTER TABLE " + q(td.Name) + " DROP COLUMN " + q(col.Name) + ";"}
			c.Down = []string{"ALTER TABLE " + q(td.Name) + " ADD COLUMN " + compare.ColumnDef(d, col) + ";"}
			c.Warnings = append(c.Warnings, "down re-adds the column empty; dropped data is not restored")
			add(c)
		}
	}
	removed := topoTables(diff.TablesRemoved, target)
	for i := len(removed) - 1; i >= 0; i-- {
		n := removed[i]
		detail := target[strings.ToLower(n)]
		kind := "table"
		if detail.Table.Type == "view" {
			kind = "view"
		}
		c := change("table:-"+n, "table-removed", n,
			fmt.Sprintf("Drop %s %s (all its data is lost)", kind, n))
		c.Destructive = true
		if kind == "view" {
			c.Up = []string{"DROP VIEW IF EXISTS " + q(n) + ";"}
			c.Down = viewReplaceSQL(d, n, detail.Table.SQL)
		} else {
			c.Up = []string{"DROP TABLE IF EXISTS " + q(n) + ";"}
			c.Down = append([]string{compare.CreateTableSQL(d, detail)},
				executableOnly(compare.IndexStatements(d, detail, detail.Indexes))...)
			c.Warnings = append(c.Warnings, "down recreates the table structure empty; dropped rows are not restored")
		}
		if len(c.Down) == 0 {
			c.Reversible = false
			c.IrreversibleReason = "previous definition is not available to recreate it"
		}
		add(c)
	}

	if changes == nil {
		changes = []model.PlannedChange{}
	}
	plan := model.MigrationPlan{
		Name: name, Version: version, TargetDriver: d.Name(),
		Changes: changes, Ignored: append([]string{}, ignored...),
		Warnings: []string{},
	}
	if plan.Ignored == nil {
		plan.Ignored = []string{}
	}
	plan.UpSQL = renderSQL(plan, "up")
	plan.DownSQL = renderSQL(plan, "down")
	for _, c := range changes {
		if c.Destructive {
			plan.Destructive = true
		}
		if !c.Reversible || c.Manual {
			plan.Irreversible = true
		}
		for _, w := range c.Warnings {
			plan.Warnings = append(plan.Warnings, c.Summary+": "+w)
		}
		if c.Manual {
			plan.Warnings = append(plan.Warnings, "Manual change not executed: "+c.Summary+" — "+c.IrreversibleReason)
		}
	}
	plan.Checksum = Checksum(plan.Version, plan.Name, plan.UpSQL, plan.DownSQL)
	return plan
}

// executableOnly drops comment-only statements from compare builders.
func executableOnly(stmts []string) []string {
	out := []string{}
	for _, s := range stmts {
		if !strings.HasPrefix(strings.TrimSpace(s), "--") {
			out = append(out, s)
		}
	}
	return out
}

func renderSQL(plan model.MigrationPlan, direction string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "-- Migration %s (%s) — generated by Database Engineering Studio.\n", plan.Version, direction)
	fmt.Fprintf(&b, "-- Target driver: %s. Review every statement before executing.\n\n", plan.TargetDriver)
	changes := plan.Changes
	if direction == "down" {
		changes = reversed(changes)
	}
	if len(changes) == 0 {
		b.WriteString("-- No changes.\n")
	}
	for _, c := range changes {
		stmts := c.Up
		if direction == "down" {
			stmts = c.Down
		}
		fmt.Fprintf(&b, "-- [%s] %s\n", c.Kind, c.Summary)
		if c.Manual && direction == "up" {
			fmt.Fprintf(&b, "-- MANUAL (not executed): %s\n", c.IrreversibleReason)
		}
		if direction == "down" && len(stmts) == 0 {
			fmt.Fprintf(&b, "-- IRREVERSIBLE: %s\n", c.IrreversibleReason)
		}
		for _, s := range stmts {
			b.WriteString(s + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func reversed(in []model.PlannedChange) []model.PlannedChange {
	out := make([]model.PlannedChange, len(in))
	for i, c := range in {
		out[len(in)-1-i] = c
	}
	return out
}

// Statements returns the executable statements of a plan in one
// direction (manual changes contribute none).
func Statements(plan model.MigrationPlan, direction string) []string {
	changes := plan.Changes
	if direction == "down" {
		changes = reversed(changes)
	}
	var out []string
	for _, c := range changes {
		if direction == "down" {
			out = append(out, c.Down...)
		} else if !c.Manual {
			out = append(out, c.Up...)
		}
	}
	return out
}

// Execute runs statements in order. Transactional drivers wrap the
// whole run in one transaction (failure = full rollback);
// implicit-commit drivers run statement by statement and stop at
// the first failure, leaving earlier statements applied — the log
// says exactly which. Returns the log and the first error.
func Execute(ctx context.Context, db *sql.DB, driver string, stmts []string) ([]model.MigrationLogEntry, bool, error) {
	transactional := Transactional(driver)
	log := []model.MigrationLogEntry{}
	run := func(exec func(string) error) error {
		for i, stmt := range stmts {
			start := time.Now()
			err := exec(stmt)
			entry := model.MigrationLogEntry{Index: i + 1, SQL: stmt,
				DurationMs: time.Since(start).Milliseconds(), Status: "ok"}
			if err != nil {
				entry.Status = "failed"
				entry.Error = err.Error()
				log = append(log, entry)
				for j := i + 1; j < len(stmts); j++ {
					log = append(log, model.MigrationLogEntry{Index: j + 1, SQL: stmts[j], Status: "skipped"})
				}
				return err
			}
			log = append(log, entry)
		}
		return nil
	}
	if transactional {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return log, true, err
		}
		if err := run(func(stmt string) error {
			_, err := tx.ExecContext(ctx, stmt)
			return err
		}); err != nil {
			_ = tx.Rollback()
			return log, true, err
		}
		if err := tx.Commit(); err != nil {
			return log, true, err
		}
		return log, true, nil
	}
	err := run(func(stmt string) error {
		_, err := db.ExecContext(ctx, stmt)
		return err
	})
	return log, false, err
}

// RecoveryGuidance explains, honestly per driver mode, what state a
// failed run left behind and how to recover.
func RecoveryGuidance(driver string, applied, total int, checkpoint string) string {
	support := SupportFor(driver)
	var b strings.Builder
	if Transactional(driver) {
		fmt.Fprintf(&b, "The migration ran in a transaction (%s), so the failure rolled back all %d statements; the target schema is unchanged. Fix the cause and run it again.", support.Label, total)
	} else {
		fmt.Fprintf(&b, "%s DDL implicitly commits: %d of %d statements were applied before the failure and stay applied. Do not re-run the whole migration blindly — compare the target against the source first, then either apply the remaining statements manually, run the down migration for the applied part, or restore the checkpoint.", support.Label, applied, total)
	}
	if checkpoint != "" {
		b.WriteString(" Checkpoint: " + checkpoint + ".")
	}
	return b.String()
}
