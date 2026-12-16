// Package designer is the Studio Phase 4 schema-designer draft model:
// reverse-engineering a live schema into a Diagram, validating the
// draft, planning it into structured DDL requests, and applying it.
//
// It never generates SQL itself and never executes frontend-supplied
// SQL: every statement comes from internal/ddl Preview (type
// allowlists, literal-only defaults, identifier quoting), planned
// against a virtual schema that evolves as requests are emitted, so
// sequencing (rename before create referencing the new name, drop
// index before drop column, child table before parent) is validated
// before anything runs. Apply executes the whole draft in one
// transaction where the dialect supports transactional DDL
// (SQLite/PostgreSQL/SQL Server); MySQL/Oracle DDL implicitly commits,
// so statements run sequentially and a failure reports how many
// completed — the preview says so up front.
package designer

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/ddl"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// ConfirmDropText is the typed confirmation required when a draft
// contains destructive changes (drop table/column/index).
const ConfirmDropText = "DROP"

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// parseType splits an introspected type like VARCHAR(255) or
// NUMERIC(10,2) into base type + length/precision/scale for the
// structured designer column.
func parseType(raw string) (base string, length, precision, scale int) {
	raw = strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(raw))), " ")
	open := strings.Index(raw, "(")
	if open < 0 || !strings.HasSuffix(raw, ")") {
		return raw, 0, 0, 0
	}
	base = strings.TrimSpace(raw[:open])
	inner := raw[open+1 : len(raw)-1]
	parts := strings.Split(inner, ",")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return raw, 0, 0, 0
		}
		nums = append(nums, n)
	}
	switch base {
	case "NUMERIC", "DECIMAL", "NUMBER":
		if len(nums) >= 1 {
			precision = nums[0]
		}
		if len(nums) >= 2 {
			scale = nums[1]
		}
	default:
		if len(nums) >= 1 {
			length = nums[0]
		}
	}
	return base, length, precision, scale
}

// typeFamily buckets a base type for FK compatibility checks.
func typeFamily(base string) string {
	switch {
	case strings.Contains(base, "INT") || strings.Contains(base, "SERIAL"):
		return "integer"
	case strings.Contains(base, "CHAR") || strings.Contains(base, "TEXT") || strings.Contains(base, "CLOB"):
		return "text"
	case base == "UUID" || base == "UNIQUEIDENTIFIER":
		return "uuid"
	case strings.Contains(base, "BOOL") || base == "BIT":
		return "boolean"
	case strings.Contains(base, "DATE") || strings.Contains(base, "TIME"):
		return "datetime"
	case strings.Contains(base, "REAL") || strings.Contains(base, "FLOAT") ||
		strings.Contains(base, "DOUBLE") || strings.Contains(base, "DECIMAL") ||
		strings.Contains(base, "NUMERIC") || strings.Contains(base, "NUMBER") ||
		strings.Contains(base, "MONEY"):
		return "decimal"
	case strings.Contains(base, "BLOB") || strings.Contains(base, "BYTEA") ||
		strings.Contains(base, "BINARY") || base == "RAW":
		return "binary"
	case strings.Contains(base, "JSON"):
		return "json"
	default:
		return ""
	}
}

// isBackingIndex reports whether an introspected index is the backing
// index of a PK/unique constraint rather than a standalone index the
// user manages: SQLite autoindexes, or a unique index over exactly the
// PK columns. Single-column unique indexes are represented as
// column.Unique (see FromDetails) and also excluded from draft indexes.
func isBackingIndex(ix model.IndexInfo, pkCols []string) bool {
	if strings.HasPrefix(lower(ix.Name), "sqlite_autoindex_") {
		return true
	}
	if ix.Unique && len(ix.Columns) == len(pkCols) && len(pkCols) > 0 {
		same := true
		for i := range pkCols {
			if !strings.EqualFold(ix.Columns[i], pkCols[i]) {
				same = false
				break
			}
		}
		if same {
			return true
		}
	}
	return false
}

func pkColumns(detail model.TableDetail) []string {
	type pkCol struct {
		name string
		pos  int
	}
	var pks []pkCol
	for _, c := range detail.Columns {
		if c.PK {
			pks = append(pks, pkCol{c.Name, c.PKPosition})
		}
	}
	sort.Slice(pks, func(i, j int) bool { return pks[i].pos < pks[j].pos })
	out := make([]string, len(pks))
	for i, p := range pks {
		out[i] = p.name
	}
	return out
}

// uniqueColumns returns columns covered by a single-column unique index
// (including constraint backing indexes) — the draft's Unique flag.
func uniqueColumns(detail model.TableDetail) map[string]bool {
	out := map[string]bool{}
	for _, ix := range detail.Indexes {
		if ix.Unique && len(ix.Columns) == 1 {
			out[lower(ix.Columns[0])] = true
		}
	}
	return out
}

// managedIndexes filters introspected indexes to the ones the draft
// manages as DiagramIndex entries.
func managedIndexes(detail model.TableDetail) []model.IndexInfo {
	pks := pkColumns(detail)
	var out []model.IndexInfo
	for _, ix := range detail.Indexes {
		if isBackingIndex(ix, pks) {
			continue
		}
		if ix.Unique && len(ix.Columns) == 1 {
			continue // represented as column.Unique
		}
		out = append(out, ix)
	}
	return out
}

// FromDetails reverse-engineers live schema details (compare.Capture)
// into a draft diagram with a layered auto-layout: referenced tables
// left, dependents right (same layering as the read-only ERD).
func FromDetails(details []model.TableDetail, driver string) model.Diagram {
	diagram := model.Diagram{Driver: driver, Tables: []model.DiagramTable{}}
	names := map[string]bool{}
	for _, d := range details {
		names[lower(d.Table.Name)] = true
	}
	depth := map[string]int{}
	for pass := 0; pass < len(details); pass++ {
		changed := false
		for _, d := range details {
			for _, fk := range d.ForeignKeys {
				if strings.EqualFold(fk.ToTable, d.Table.Name) || !names[lower(fk.ToTable)] {
					continue
				}
				want := depth[lower(fk.ToTable)] + 1
				if want > depth[lower(d.Table.Name)] && want <= len(details) {
					depth[lower(d.Table.Name)] = want
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
	layerY := map[int]float64{}
	sorted := append([]model.TableDetail{}, details...)
	sort.Slice(sorted, func(i, j int) bool {
		di, dj := depth[lower(sorted[i].Table.Name)], depth[lower(sorted[j].Table.Name)]
		if di != dj {
			return di < dj
		}
		return lower(sorted[i].Table.Name) < lower(sorted[j].Table.Name)
	})
	for _, d := range sorted {
		uniq := uniqueColumns(d)
		fkByCol := map[string]model.FKInfo{}
		for _, fk := range d.ForeignKeys {
			if _, ok := fkByCol[lower(fk.FromColumn)]; !ok {
				fkByCol[lower(fk.FromColumn)] = fk
			}
		}
		table := model.DiagramTable{
			ID:           "t:" + d.Table.Name,
			OriginalName: d.Table.Name,
			Name:         d.Table.Name,
			Type:         d.Table.Type,
			Columns:      []model.DiagramColumn{},
			Indexes:      []model.DiagramIndex{},
		}
		if table.Type == "" {
			table.Type = "table"
		}
		for _, c := range d.Columns {
			base, length, precision, scale := parseType(c.Type)
			col := model.DiagramColumn{
				ID:           "c:" + d.Table.Name + "." + c.Name,
				OriginalName: c.Name,
			}
			col.Name = c.Name
			col.Type = base
			col.Length = length
			col.Precision = precision
			col.Scale = scale
			col.Nullable = !c.NotNull
			col.PrimaryKey = c.PK
			col.Unique = uniq[lower(c.Name)] && !c.PK
			col.HasDefault = c.HasDefault
			col.DefaultValue = c.DefaultValue
			if fk, ok := fkByCol[lower(c.Name)]; ok {
				col.RefTable = fk.ToTable
				col.RefColumn = fk.ToColumn
				col.OnDelete = fk.OnDelete
				col.OnUpdate = fk.OnUpdate
			}
			table.Columns = append(table.Columns, col)
		}
		for _, ix := range managedIndexes(d) {
			table.Indexes = append(table.Indexes, model.DiagramIndex{
				ID:           "i:" + d.Table.Name + "." + ix.Name,
				OriginalName: ix.Name,
				Name:         ix.Name,
				Columns:      append([]string{}, ix.Columns...),
				Unique:       ix.Unique,
			})
		}
		dpt := depth[lower(d.Table.Name)]
		shown := len(table.Columns)
		if shown > 10 {
			shown = 10
		}
		h := 44 + float64(shown)*20
		table.X = 24 + float64(dpt)*312
		table.Y = 24 + layerY[dpt]
		layerY[dpt] += h + 36
		diagram.Tables = append(diagram.Tables, table)
	}
	return diagram
}

// renameMaps builds original->final name maps for tables and per-table
// columns, used to compare draft FKs/indexes against live metadata
// after renames.
func renameMaps(diagram model.Diagram) (tableRename map[string]string, colRename map[string]map[string]string) {
	tableRename = map[string]string{}
	colRename = map[string]map[string]string{}
	for _, t := range diagram.Tables {
		if t.OriginalName != "" {
			tableRename[lower(t.OriginalName)] = t.Name
			m := map[string]string{}
			for _, c := range t.Columns {
				if c.OriginalName != "" {
					m[lower(c.OriginalName)] = c.Name
				}
			}
			colRename[lower(t.OriginalName)] = m
		}
	}
	return tableRename, colRename
}

func liveByOriginal(live []model.TableDetail) map[string]model.TableDetail {
	out := map[string]model.TableDetail{}
	for _, d := range live {
		out[lower(d.Table.Name)] = d
	}
	return out
}

// sameBaseType compares designer base types tolerating common aliases
// (INT vs INTEGER) so an alias-equivalent dropdown pick is not flagged
// as an unsupported type change.
func sameBaseType(a, b string) bool {
	norm := func(s string) string {
		s = strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(s))), " ")
		switch s {
		case "INT", "INT4":
			return "INTEGER"
		case "INT8":
			return "BIGINT"
		case "INT2":
			return "SMALLINT"
		case "BOOL":
			return "BOOLEAN"
		case "DECIMAL":
			return "NUMERIC"
		}
		return s
	}
	return norm(a) == norm(b)
}

// Validate checks the draft structurally and against the live schema.
// Errors block apply; warnings are advisory. Unsupported edits to
// existing columns (type/nullability/default/PK change, FK removal or
// retarget, unique removal) are errors with an honest explanation —
// the structured DDL path deliberately does not rebuild tables.
func Validate(diagram model.Diagram, live []model.TableDetail, dialectName string) []model.DiagramIssue {
	var issues []model.DiagramIssue
	errf := func(table, format string, args ...any) {
		issues = append(issues, model.DiagramIssue{Severity: "error", Table: table, Message: fmt.Sprintf(format, args...)})
	}
	warnf := func(table, format string, args ...any) {
		issues = append(issues, model.DiagramIssue{Severity: "warning", Table: table, Message: fmt.Sprintf(format, args...)})
	}
	liveMap := liveByOriginal(live)
	tableRename, colRename := renameMaps(diagram)

	// Final-name table lookup (surviving tables only) for FK targets.
	finalTables := map[string]model.DiagramTable{}
	seenNames := map[string]string{}
	for _, t := range diagram.Tables {
		if t.Deleted {
			continue
		}
		if strings.TrimSpace(t.Name) == "" {
			errf("", "A table has an empty name")
			continue
		}
		if prev, dup := seenNames[lower(t.Name)]; dup {
			errf(t.Name, "Duplicate table name %q (also used by %q)", t.Name, prev)
		}
		seenNames[lower(t.Name)] = t.Name
		finalTables[lower(t.Name)] = t
	}

	indexNames := map[string]string{}
	for _, t := range diagram.Tables {
		if t.Deleted {
			if t.OriginalName != "" {
				if d, ok := liveMap[lower(t.OriginalName)]; ok && d.Table.Type == "view" {
					errf(t.Name, "%s is a view — views are read-only in the designer and cannot be dropped here", t.Name)
				}
			}
			continue
		}
		isView := t.Type == "view"
		if len(t.Columns) == 0 {
			errf(t.Name, "Table %s has no columns", t.Name)
		}
		colSeen := map[string]bool{}
		hasPK := false
		for _, c := range t.Columns {
			if strings.TrimSpace(c.Name) == "" {
				errf(t.Name, "Table %s has a column with an empty name", t.Name)
				continue
			}
			if colSeen[lower(c.Name)] {
				errf(t.Name, "Duplicate column %s in table %s", c.Name, t.Name)
			}
			colSeen[lower(c.Name)] = true
			if c.PrimaryKey {
				hasPK = true
			}
			if c.OriginalName == "" && t.OriginalName != "" && (c.PrimaryKey || c.AutoIncrement) {
				errf(t.Name, "Column %s.%s: adding a primary-key/auto-increment column to an existing table is not supported — create a new table and migrate data", t.Name, c.Name)
			}
			// Relationship checks.
			if strings.TrimSpace(c.RefTable) != "" {
				target, ok := finalTables[lower(c.RefTable)]
				if !ok {
					errf(t.Name, "Relationship %s.%s references missing table %s (orphan foreign key)", t.Name, c.Name, c.RefTable)
				} else {
					var refCol *model.DiagramColumn
					for i := range target.Columns {
						if strings.EqualFold(target.Columns[i].Name, c.RefColumn) {
							refCol = &target.Columns[i]
							break
						}
					}
					if refCol == nil {
						errf(t.Name, "Relationship %s.%s references missing column %s.%s", t.Name, c.Name, c.RefTable, c.RefColumn)
					} else {
						fa, fb := typeFamily(strings.ToUpper(c.Type)), typeFamily(strings.ToUpper(refCol.Type))
						if fa != "" && fb != "" && fa != fb && !(fa == "uuid" && fb == "text") && !(fa == "text" && fb == "uuid") {
							errf(t.Name, "Relationship %s.%s type %s does not match referenced %s.%s type %s", t.Name, c.Name, c.Type, c.RefTable, c.RefColumn, refCol.Type)
						}
						if !refCol.PrimaryKey && !refCol.Unique {
							warnf(t.Name, "Relationship %s.%s references %s.%s, which is neither primary key nor unique — most databases reject this foreign key", t.Name, c.Name, c.RefTable, c.RefColumn)
						}
					}
				}
			}
		}
		if !hasPK && !isView {
			warnf(t.Name, "Table %s has no primary key", t.Name)
		}
		for _, ix := range t.Indexes {
			if strings.TrimSpace(ix.Name) == "" {
				errf(t.Name, "Table %s has an index with an empty name", t.Name)
				continue
			}
			if prev, dup := indexNames[lower(ix.Name)]; dup && prev != t.Name {
				warnf(t.Name, "Index name %s is also used on %s — some dialects require schema-unique index names", ix.Name, prev)
			}
			indexNames[lower(ix.Name)] = t.Name
			if len(ix.Columns) == 0 {
				errf(t.Name, "Index %s on %s has no columns", ix.Name, t.Name)
			}
			for _, colName := range ix.Columns {
				if !colSeen[lower(colName)] {
					errf(t.Name, "Index %s on %s references missing column %s", ix.Name, t.Name, colName)
				}
			}
		}

		// Existing-table edit limits.
		if t.OriginalName == "" {
			continue
		}
		detail, ok := liveMap[lower(t.OriginalName)]
		if !ok {
			errf(t.Name, "Table %s no longer exists in the live schema — reload the diagram", t.OriginalName)
			continue
		}
		if detail.Table.Type == "view" {
			changed := !strings.EqualFold(t.Name, t.OriginalName) || len(t.Columns) != len(detail.Columns) || len(t.Indexes) > 0
			if !changed {
				for _, c := range t.Columns {
					if c.OriginalName == "" || !strings.EqualFold(c.Name, c.OriginalName) {
						changed = true
					}
				}
			}
			if changed {
				errf(t.Name, "%s is a view — views are read-only in the designer; edit the view definition in SQL Studio", t.Name)
			}
			continue
		}
		liveCols := map[string]model.ColumnInfo{}
		for _, c := range detail.Columns {
			liveCols[lower(c.Name)] = c
		}
		liveFKs := map[string]model.FKInfo{}
		for _, fk := range detail.ForeignKeys {
			if _, ok := liveFKs[lower(fk.FromColumn)]; !ok {
				liveFKs[lower(fk.FromColumn)] = fk
			}
		}
		liveUnique := uniqueColumns(detail)
		for _, c := range t.Columns {
			if c.OriginalName == "" {
				continue
			}
			lc, ok := liveCols[lower(c.OriginalName)]
			if !ok {
				errf(t.Name, "Column %s.%s no longer exists in the live schema — reload the diagram", t.Name, c.OriginalName)
				continue
			}
			base, length, precision, scale := parseType(lc.Type)
			if !sameBaseType(c.Type, base) || c.Length != length || c.Precision != precision || c.Scale != scale {
				errf(t.Name, "Column %s.%s type change (%s to %s) is not supported in the designer — it needs a table rebuild/migration; revert the type or use SQL Studio", t.Name, c.Name, lc.Type, c.Type)
			}
			if c.Nullable != !lc.NotNull {
				errf(t.Name, "Column %s.%s nullability change is not supported in the designer — revert it or use SQL Studio", t.Name, c.Name)
			}
			if c.PrimaryKey != lc.PK {
				errf(t.Name, "Column %s.%s primary-key change is not supported in the designer — it needs a table rebuild/migration", t.Name, c.Name)
			}
			if c.AutoIncrement {
				errf(t.Name, "Column %s.%s: auto-increment cannot be added to an existing column in the designer", t.Name, c.Name)
			}
			if c.HasDefault != lc.HasDefault || (c.HasDefault && c.DefaultValue != lc.DefaultValue) {
				errf(t.Name, "Column %s.%s default change is not supported in the designer — revert it or use SQL Studio", t.Name, c.Name)
			}
			if liveUnique[lower(c.OriginalName)] && !lc.PK && !c.Unique {
				errf(t.Name, "Column %s.%s: removing the unique constraint is not supported in the designer — revert it or use SQL Studio", t.Name, c.Name)
			}
			liveFK, hasLiveFK := liveFKs[lower(c.OriginalName)]
			hasDraftFK := strings.TrimSpace(c.RefTable) != ""
			switch {
			case hasLiveFK && !hasDraftFK:
				errf(t.Name, "Relationship %s.%s cannot be removed in the designer (constraint name unknown / table rebuild on SQLite) — revert it or use SQL Studio", t.Name, c.Name)
			case hasLiveFK && hasDraftFK:
				wantTable := liveFK.ToTable
				if renamed, ok := tableRename[lower(liveFK.ToTable)]; ok {
					wantTable = renamed
				}
				wantCol := liveFK.ToColumn
				if m, ok := colRename[lower(liveFK.ToTable)]; ok {
					if renamed, ok := m[lower(liveFK.ToColumn)]; ok {
						wantCol = renamed
					}
				}
				if !strings.EqualFold(c.RefTable, wantTable) || !strings.EqualFold(c.RefColumn, wantCol) ||
					!strings.EqualFold(c.OnDelete, liveFK.OnDelete) || !strings.EqualFold(c.OnUpdate, liveFK.OnUpdate) {
					errf(t.Name, "Relationship %s.%s cannot be retargeted in the designer — revert it or use SQL Studio", t.Name, c.Name)
				}
			case !hasLiveFK && hasDraftFK && dialectName == "sqlite":
				errf(t.Name, "Relationship %s.%s: SQLite cannot add a foreign key to an existing column without rebuilding the table — add a new FK column instead", t.Name, c.Name)
			}
		}
		// Dropped columns that are PK/FK/indexed will likely be rejected.
		draftOriginals := map[string]bool{}
		for _, c := range t.Columns {
			if c.OriginalName != "" {
				draftOriginals[lower(c.OriginalName)] = true
			}
		}
		for _, lc := range detail.Columns {
			if draftOriginals[lower(lc.Name)] {
				continue
			}
			if lc.PK {
				warnf(t.Name, "Dropping primary-key column %s.%s — the database will likely reject this", t.Name, lc.Name)
			}
			if _, isFK := liveFKs[lower(lc.Name)]; isFK {
				warnf(t.Name, "Dropping foreign-key column %s.%s — the database will likely reject this while the constraint exists", t.Name, lc.Name)
			}
		}
	}
	if issues == nil {
		issues = []model.DiagramIssue{}
	}
	return issues
}

func hasErrors(issues []model.DiagramIssue) bool {
	for _, i := range issues {
		if i.Severity == "error" {
			return true
		}
	}
	return false
}

// planner emits structured DDL requests against a virtual schema.
type planner struct {
	dialect  drivers.Dialect
	virtual  map[string]*model.TableDetail // by lower current name
	preview  model.DraftPreview
	warnSeen map[string]bool
	failed   bool
}

func copyDetail(d model.TableDetail) *model.TableDetail {
	out := d
	out.Columns = append([]model.ColumnInfo{}, d.Columns...)
	out.Indexes = append([]model.IndexInfo{}, d.Indexes...)
	out.ForeignKeys = append([]model.FKInfo{}, d.ForeignKeys...)
	return &out
}

func (p *planner) emit(req model.DDLRequest, change model.DraftChange) {
	if p.failed {
		return
	}
	var existing *model.TableDetail
	if !strings.EqualFold(req.Action, "create_table") {
		existing = p.virtual[lower(req.Table)]
		if existing == nil {
			// Synthesize from the request table so ddl validation of
			// columns still runs for just-created tables handled by
			// the caller; a truly missing table is a planning error.
			p.preview.Issues = append(p.preview.Issues, model.DiagramIssue{
				Severity: "error", Table: req.Table,
				Message: fmt.Sprintf("Cannot plan %s on %s: table not in live or draft schema", req.Action, req.Table),
			})
			p.failed = true
			return
		}
	}
	preview, err := ddl.Preview(p.dialect, req, existing)
	if err != nil {
		p.preview.Issues = append(p.preview.Issues, model.DiagramIssue{
			Severity: "error", Table: req.Table, Message: err.Error(),
		})
		p.failed = true
		return
	}
	p.preview.Statements = append(p.preview.Statements, preview.Statements...)
	for _, w := range preview.Warnings {
		if !p.warnSeen[w] {
			p.warnSeen[w] = true
			p.preview.Warnings = append(p.preview.Warnings, w)
		}
	}
	if change.Destructive || preview.Destructive {
		change.Destructive = true
		p.preview.Destructive = true
	}
	p.preview.Changes = append(p.preview.Changes, change)
	p.applyVirtual(req)
}

// applyVirtual folds an emitted request into the virtual schema so the
// next request validates against the post-change shape.
func (p *planner) applyVirtual(req model.DDLRequest) {
	switch strings.ToLower(req.Action) {
	case "create_table":
		detail := &model.TableDetail{
			Table:       model.TableInfo{Name: req.Table, Type: "table"},
			Columns:     []model.ColumnInfo{},
			Indexes:     []model.IndexInfo{},
			ForeignKeys: []model.FKInfo{},
		}
		for _, c := range req.Columns {
			detail.Columns = append(detail.Columns, model.ColumnInfo{
				Name: c.Name, Type: c.Type, NotNull: !c.Nullable || c.PrimaryKey, PK: c.PrimaryKey,
			})
			if c.RefTable != "" {
				detail.ForeignKeys = append(detail.ForeignKeys, model.FKInfo{
					FromColumn: c.Name, ToTable: c.RefTable, ToColumn: c.RefColumn,
					OnDelete: c.OnDelete, OnUpdate: c.OnUpdate,
				})
			}
		}
		p.virtual[lower(req.Table)] = detail
	case "drop_table":
		delete(p.virtual, lower(req.Table))
	case "rename_table":
		if d, ok := p.virtual[lower(req.Table)]; ok {
			delete(p.virtual, lower(req.Table))
			d.Table.Name = req.NewName
			p.virtual[lower(req.NewName)] = d
		}
		for _, d := range p.virtual {
			for i := range d.ForeignKeys {
				if strings.EqualFold(d.ForeignKeys[i].ToTable, req.Table) {
					d.ForeignKeys[i].ToTable = req.NewName
				}
			}
		}
	case "add_column":
		if d := p.virtual[lower(req.Table)]; d != nil {
			c := req.Column
			d.Columns = append(d.Columns, model.ColumnInfo{
				Name: c.Name, Type: c.Type, NotNull: !c.Nullable, PK: c.PrimaryKey,
			})
			if c.RefTable != "" {
				d.ForeignKeys = append(d.ForeignKeys, model.FKInfo{
					FromColumn: c.Name, ToTable: c.RefTable, ToColumn: c.RefColumn,
					OnDelete: c.OnDelete, OnUpdate: c.OnUpdate,
				})
			}
		}
	case "drop_column":
		if d := p.virtual[lower(req.Table)]; d != nil {
			name := req.Column.Name
			cols := d.Columns[:0]
			for _, c := range d.Columns {
				if !strings.EqualFold(c.Name, name) {
					cols = append(cols, c)
				}
			}
			d.Columns = cols
			fks := d.ForeignKeys[:0]
			for _, fk := range d.ForeignKeys {
				if !strings.EqualFold(fk.FromColumn, name) {
					fks = append(fks, fk)
				}
			}
			d.ForeignKeys = fks
			idxs := d.Indexes[:0]
			for _, ix := range d.Indexes {
				uses := false
				for _, c := range ix.Columns {
					if strings.EqualFold(c, name) {
						uses = true
					}
				}
				if !uses {
					idxs = append(idxs, ix)
				}
			}
			d.Indexes = idxs
		}
	case "rename_column":
		if d := p.virtual[lower(req.Table)]; d != nil {
			for i := range d.Columns {
				if strings.EqualFold(d.Columns[i].Name, req.Column.Name) {
					d.Columns[i].Name = req.NewName
				}
			}
			for i := range d.Indexes {
				for j := range d.Indexes[i].Columns {
					if strings.EqualFold(d.Indexes[i].Columns[j], req.Column.Name) {
						d.Indexes[i].Columns[j] = req.NewName
					}
				}
			}
			for i := range d.ForeignKeys {
				if strings.EqualFold(d.ForeignKeys[i].FromColumn, req.Column.Name) {
					d.ForeignKeys[i].FromColumn = req.NewName
				}
			}
		}
		for _, d := range p.virtual {
			for i := range d.ForeignKeys {
				if strings.EqualFold(d.ForeignKeys[i].ToTable, req.Table) &&
					strings.EqualFold(d.ForeignKeys[i].ToColumn, req.Column.Name) {
					d.ForeignKeys[i].ToColumn = req.NewName
				}
			}
		}
	case "add_index":
		if d := p.virtual[lower(req.Table)]; d != nil {
			name := req.IndexName
			if name == "" {
				name = "idx_" + req.Table + "_" + strings.Join(req.IndexColumns, "_")
			}
			d.Indexes = append(d.Indexes, model.IndexInfo{Name: name, Unique: req.Unique, Columns: append([]string{}, req.IndexColumns...)})
		}
	case "drop_index":
		if d := p.virtual[lower(req.Table)]; d != nil {
			idxs := d.Indexes[:0]
			for _, ix := range d.Indexes {
				if !strings.EqualFold(ix.Name, req.IndexName) {
					idxs = append(idxs, ix)
				}
			}
			d.Indexes = idxs
		}
	case "add_foreign_key":
		if d := p.virtual[lower(req.Table)]; d != nil {
			fk := req.ForeignKey
			d.ForeignKeys = append(d.ForeignKeys, model.FKInfo{
				FromColumn: fk.Column, ToTable: fk.RefTable, ToColumn: fk.RefColumn,
				OnDelete: fk.OnDelete, OnUpdate: fk.OnUpdate,
			})
		}
	}
}

func designerColumns(t model.DiagramTable) []model.DesignerColumn {
	out := make([]model.DesignerColumn, len(t.Columns))
	for i, c := range t.Columns {
		out[i] = c.DesignerColumn
	}
	return out
}

// topoNewTables orders new tables so referenced tables are created
// first. It returns the order plus any tables left in FK cycles.
func topoNewTables(tables []model.DiagramTable) (ordered, cyclic []model.DiagramTable) {
	byName := map[string]model.DiagramTable{}
	for _, t := range tables {
		byName[lower(t.Name)] = t
	}
	done := map[string]bool{}
	remaining := append([]model.DiagramTable{}, tables...)
	for len(remaining) > 0 {
		progress := false
		var next []model.DiagramTable
		for _, t := range remaining {
			ready := true
			for _, c := range t.Columns {
				if c.RefTable == "" || strings.EqualFold(c.RefTable, t.Name) {
					continue
				}
				if _, isNew := byName[lower(c.RefTable)]; isNew && !done[lower(c.RefTable)] {
					ready = false
					break
				}
			}
			if ready {
				ordered = append(ordered, t)
				done[lower(t.Name)] = true
				progress = true
			} else {
				next = append(next, t)
			}
		}
		if !progress {
			return ordered, next
		}
		remaining = next
	}
	return ordered, nil
}

// Preview validates the draft and plans it into DDL statements +
// a human change list. When validation errors exist, Statements is
// empty (the draft cannot apply) but Changes still lists what was
// staged. ReadOnly is reported, not enforced here — Apply enforces it.
func Preview(dialect drivers.Dialect, diagram model.Diagram, live []model.TableDetail, readOnly bool) model.DraftPreview {
	issues := Validate(diagram, live, dialect.Name())
	p := &planner{
		dialect:  dialect,
		virtual:  map[string]*model.TableDetail{},
		warnSeen: map[string]bool{},
		preview: model.DraftPreview{
			Statements:    []string{},
			Changes:       []model.DraftChange{},
			Issues:        issues,
			Warnings:      []string{},
			Transactional: dialect.Name() != "mysql" && dialect.Name() != "oracle",
			ReadOnly:      readOnly,
		},
	}
	for _, d := range live {
		p.virtual[lower(d.Table.Name)] = copyDetail(d)
	}
	liveMap := liveByOriginal(live)
	_, colRename := renameMaps(diagram)

	var newTables, existingTables, deletedTables []model.DiagramTable
	for _, t := range diagram.Tables {
		switch {
		case t.Deleted && t.OriginalName != "":
			deletedTables = append(deletedTables, t)
		case t.Deleted:
			// Created and deleted inside the draft: no-op.
		case t.OriginalName == "":
			newTables = append(newTables, t)
		default:
			existingTables = append(existingTables, t)
		}
	}

	// 1. Rename tables first so later statements use final names.
	for _, t := range existingTables {
		if !strings.EqualFold(t.Name, t.OriginalName) {
			p.emit(model.DDLRequest{Action: "rename_table", Table: t.OriginalName, NewName: t.Name},
				model.DraftChange{Kind: "rename_table", Table: t.Name, Detail: fmt.Sprintf("Rename table %s to %s", t.OriginalName, t.Name)})
		}
	}

	// 2. Create new tables (referenced first; cycles handled honestly).
	ordered, cyclic := topoNewTables(newTables)
	create := func(t model.DiagramTable, stripRefs bool) []model.DesignerColumn {
		cols := designerColumns(t)
		var stripped []model.DesignerColumn
		if stripRefs {
			for i := range cols {
				if cols[i].RefTable != "" && !strings.EqualFold(cols[i].RefTable, t.Name) {
					stripped = append(stripped, cols[i])
					cols[i].RefTable, cols[i].RefColumn = "", ""
					cols[i].OnDelete, cols[i].OnUpdate = "", ""
				}
			}
		}
		p.emit(model.DDLRequest{Action: "create_table", Table: t.Name, Columns: cols},
			model.DraftChange{Kind: "create_table", Table: t.Name, Detail: fmt.Sprintf("Create table %s (%d columns)", t.Name, len(t.Columns))})
		return stripped
	}
	for _, t := range ordered {
		create(t, false)
	}
	if len(cyclic) > 0 {
		if dialect.Name() == "sqlite" {
			// SQLite accepts forward references in CREATE TABLE.
			for _, t := range cyclic {
				create(t, false)
			}
		} else {
			type deferred struct {
				table string
				col   model.DesignerColumn
			}
			var defs []deferred
			for _, t := range cyclic {
				for _, c := range create(t, true) {
					defs = append(defs, deferred{t.Name, c})
				}
			}
			for _, d := range defs {
				p.emit(model.DDLRequest{Action: "add_foreign_key", Table: d.table,
					ForeignKey: model.DesignerForeignKey{Column: d.col.Name, RefTable: d.col.RefTable, RefColumn: d.col.RefColumn, OnDelete: d.col.OnDelete, OnUpdate: d.col.OnUpdate}},
					model.DraftChange{Kind: "add_foreign_key", Table: d.table, Detail: fmt.Sprintf("Add relationship %s.%s -> %s.%s (FK cycle)", d.table, d.col.Name, d.col.RefTable, d.col.RefColumn)})
			}
		}
	}
	// Indexes on new tables.
	for _, t := range newTables {
		for _, ix := range t.Indexes {
			p.emit(model.DDLRequest{Action: "add_index", Table: t.Name, IndexName: ix.Name, IndexColumns: ix.Columns, Unique: ix.Unique},
				model.DraftChange{Kind: "add_index", Table: t.Name, Detail: fmt.Sprintf("Create %sindex %s on %s (%s)", uniqueWord(ix.Unique), ix.Name, t.Name, strings.Join(ix.Columns, ", "))})
		}
	}

	// 3. Existing tables.
	for _, t := range existingTables {
		detail, ok := liveMap[lower(t.OriginalName)]
		if !ok || detail.Table.Type == "view" {
			continue
		}
		renames := colRename[lower(t.OriginalName)]
		// 3a. Drop removed/changed indexes before column drops.
		draftIxByOriginal := map[string]model.DiagramIndex{}
		for _, ix := range t.Indexes {
			if ix.OriginalName != "" {
				draftIxByOriginal[lower(ix.OriginalName)] = ix
			}
		}
		var changedIndexes []model.DiagramIndex
		for _, liveIx := range managedIndexes(detail) {
			draftIx, kept := draftIxByOriginal[lower(liveIx.Name)]
			changed := false
			if kept {
				mapped := make([]string, len(liveIx.Columns))
				for i, c := range liveIx.Columns {
					if renamed, ok := renames[lower(c)]; ok {
						mapped[i] = renamed
					} else {
						mapped[i] = c
					}
				}
				changed = draftIx.Unique != liveIx.Unique ||
					!strings.EqualFold(draftIx.Name, liveIx.Name) ||
					!equalStringsFold(mapped, draftIx.Columns)
			}
			if !kept || changed {
				p.emit(model.DDLRequest{Action: "drop_index", Table: t.Name, IndexName: liveIx.Name},
					model.DraftChange{Kind: "drop_index", Table: t.Name, Detail: fmt.Sprintf("Drop index %s on %s", liveIx.Name, t.Name), Destructive: true})
				if kept && changed {
					changedIndexes = append(changedIndexes, draftIx)
				}
			}
		}
		// 3b. Rename columns.
		for _, c := range t.Columns {
			if c.OriginalName != "" && !strings.EqualFold(c.Name, c.OriginalName) {
				p.emit(model.DDLRequest{Action: "rename_column", Table: t.Name, Column: model.DesignerColumn{Name: c.OriginalName}, NewName: c.Name},
					model.DraftChange{Kind: "rename_column", Table: t.Name, Detail: fmt.Sprintf("Rename column %s.%s to %s", t.Name, c.OriginalName, c.Name)})
			}
		}
		// 3c. Add new columns (FK inline/constraint via ddl).
		for _, c := range t.Columns {
			if c.OriginalName == "" {
				detailText := fmt.Sprintf("Add column %s.%s %s", t.Name, c.Name, c.Type)
				if c.RefTable != "" {
					detailText += fmt.Sprintf(" -> %s.%s (%s)", c.RefTable, c.RefColumn, cardinality(c))
				}
				p.emit(model.DDLRequest{Action: "add_column", Table: t.Name, Column: c.DesignerColumn},
					model.DraftChange{Kind: "add_column", Table: t.Name, Detail: detailText})
			}
		}
		// 3d. FK added to an existing column; unique switched on.
		liveFKCols := map[string]bool{}
		for _, fk := range detail.ForeignKeys {
			liveFKCols[lower(fk.FromColumn)] = true
		}
		liveUnique := uniqueColumns(detail)
		for _, c := range t.Columns {
			if c.OriginalName == "" {
				continue
			}
			if c.RefTable != "" && !liveFKCols[lower(c.OriginalName)] {
				p.emit(model.DDLRequest{Action: "add_foreign_key", Table: t.Name,
					ForeignKey: model.DesignerForeignKey{Column: c.Name, RefTable: c.RefTable, RefColumn: c.RefColumn, OnDelete: c.OnDelete, OnUpdate: c.OnUpdate}},
					model.DraftChange{Kind: "add_foreign_key", Table: t.Name, Detail: fmt.Sprintf("Add relationship %s.%s -> %s.%s (%s)", t.Name, c.Name, c.RefTable, c.RefColumn, cardinality(c))})
			}
			if c.Unique && !liveUnique[lower(c.OriginalName)] {
				ixName := "uq_" + t.Name + "_" + c.Name
				p.emit(model.DDLRequest{Action: "add_index", Table: t.Name, IndexName: ixName, IndexColumns: []string{c.Name}, Unique: true},
					model.DraftChange{Kind: "add_index", Table: t.Name, Detail: fmt.Sprintf("Create unique index %s on %s (%s)", ixName, t.Name, c.Name)})
			}
		}
		// 3e. Drop removed columns.
		draftOriginals := map[string]bool{}
		for _, c := range t.Columns {
			if c.OriginalName != "" {
				draftOriginals[lower(c.OriginalName)] = true
			}
		}
		for _, lc := range detail.Columns {
			if !draftOriginals[lower(lc.Name)] {
				p.emit(model.DDLRequest{Action: "drop_column", Table: t.Name, Column: model.DesignerColumn{Name: lc.Name}},
					model.DraftChange{Kind: "drop_column", Table: t.Name, Detail: fmt.Sprintf("Drop column %s.%s (data deleted)", t.Name, lc.Name), Destructive: true})
			}
		}
		// 3f. Add new + changed indexes.
		for _, ix := range t.Indexes {
			if ix.OriginalName == "" {
				p.emit(model.DDLRequest{Action: "add_index", Table: t.Name, IndexName: ix.Name, IndexColumns: ix.Columns, Unique: ix.Unique},
					model.DraftChange{Kind: "add_index", Table: t.Name, Detail: fmt.Sprintf("Create %sindex %s on %s (%s)", uniqueWord(ix.Unique), ix.Name, t.Name, strings.Join(ix.Columns, ", "))})
			}
		}
		for _, ix := range changedIndexes {
			p.emit(model.DDLRequest{Action: "add_index", Table: t.Name, IndexName: ix.Name, IndexColumns: ix.Columns, Unique: ix.Unique},
				model.DraftChange{Kind: "add_index", Table: t.Name, Detail: fmt.Sprintf("Recreate %sindex %s on %s (%s)", uniqueWord(ix.Unique), ix.Name, t.Name, strings.Join(ix.Columns, ", "))})
		}
	}

	// 4. Drop deleted tables, referencing (child) tables first.
	for _, t := range dropOrder(deletedTables, liveMap) {
		p.emit(model.DDLRequest{Action: "drop_table", Table: t.OriginalName},
			model.DraftChange{Kind: "drop_table", Table: t.OriginalName, Detail: fmt.Sprintf("Drop table %s (all rows deleted)", t.OriginalName), Destructive: true})
	}

	if p.preview.Destructive {
		p.preview.ConfirmText = ConfirmDropText
	}
	p.preview.Valid = !hasErrors(p.preview.Issues)
	if !p.preview.Valid {
		// No runnable SQL for an invalid draft — fix the issues first.
		p.preview.Statements = []string{}
	}
	return p.preview
}

func uniqueWord(u bool) string {
	if u {
		return "unique "
	}
	return ""
}

// cardinality labels a relationship: unique/PK FK column = 1-1, else 1-N.
func cardinality(c model.DiagramColumn) string {
	if c.Unique || c.PrimaryKey {
		return "1-1"
	}
	return "1-N"
}

func equalStringsFold(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

// dropOrder sorts deleted tables so a table referencing another deleted
// table is dropped first. Cycles fall back to name order (the database
// may reject; the transaction rolls back where supported).
func dropOrder(deleted []model.DiagramTable, liveMap map[string]model.TableDetail) []model.DiagramTable {
	byOriginal := map[string]model.DiagramTable{}
	for _, t := range deleted {
		byOriginal[lower(t.OriginalName)] = t
	}
	var ordered []model.DiagramTable
	done := map[string]bool{}
	remaining := append([]model.DiagramTable{}, deleted...)
	sort.Slice(remaining, func(i, j int) bool { return lower(remaining[i].OriginalName) < lower(remaining[j].OriginalName) })
	for len(remaining) > 0 {
		progress := false
		var next []model.DiagramTable
		for _, t := range remaining {
			// Ready when no other remaining table references this one.
			referenced := false
			for _, other := range remaining {
				if strings.EqualFold(other.OriginalName, t.OriginalName) {
					continue
				}
				if detail, ok := liveMap[lower(other.OriginalName)]; ok {
					for _, fk := range detail.ForeignKeys {
						if strings.EqualFold(fk.ToTable, t.OriginalName) {
							referenced = true
						}
					}
				}
			}
			if !referenced {
				ordered = append(ordered, t)
				done[lower(t.OriginalName)] = true
				progress = true
			} else {
				next = append(next, t)
			}
		}
		if !progress {
			ordered = append(ordered, next...)
			break
		}
		remaining = next
	}
	return ordered
}

// GenerateSQL renders the diagram as CREATE TABLE/INDEX SQL for one
// dialect (diagram -> SQL export). Views are skipped with a warning.
// The SQL is for export/copy; this call never executes it.
func GenerateSQL(dialectName string, diagram model.Diagram) (model.DiagramSQL, error) {
	dialect, err := drivers.For(model.Profile{Driver: dialectName})
	if err != nil {
		return model.DiagramSQL{}, err
	}
	stripped := model.Diagram{Driver: dialect.Name(), Tables: []model.DiagramTable{}}
	var issues []model.DiagramIssue
	for _, t := range diagram.Tables {
		if t.Deleted {
			continue
		}
		if t.Type == "view" {
			issues = append(issues, model.DiagramIssue{Severity: "warning", Table: t.Name,
				Message: fmt.Sprintf("View %s skipped — diagram SQL generation covers tables and indexes only", t.Name)})
			continue
		}
		nt := t
		nt.OriginalName = ""
		nt.Columns = append([]model.DiagramColumn{}, t.Columns...)
		for i := range nt.Columns {
			nt.Columns[i].OriginalName = ""
		}
		nt.Indexes = append([]model.DiagramIndex{}, t.Indexes...)
		for i := range nt.Indexes {
			nt.Indexes[i].OriginalName = ""
		}
		stripped.Tables = append(stripped.Tables, nt)
	}
	preview := Preview(dialect, stripped, nil, false)
	issues = append(issues, preview.Issues...)
	header := fmt.Sprintf("-- Schema diagram SQL (%s) — generated by DB Quick-Browser Schema Designer.\n-- Review before running; types are mapped to the %s designer type list.\n\n", dialect.Name(), dialect.Name())
	return model.DiagramSQL{
		Dialect: dialect.Name(),
		SQL:     header + strings.Join(preview.Statements, "\n\n") + "\n",
		Issues:  issues,
	}, nil
}

// Apply re-plans the draft server-side, enforces read-only, validation
// and destructive confirmation, then executes. Transactional dialects
// run in one transaction; MySQL/Oracle run sequentially (implicit
// commit) and report the completed count on failure.
func Apply(ctx context.Context, db *sql.DB, dialect drivers.Dialect,
	diagram model.Diagram, live []model.TableDetail, readOnly bool, confirmText string,
) (model.DraftPreview, model.DraftApplyResult, error) {
	preview := Preview(dialect, diagram, live, readOnly)
	if readOnly {
		return preview, model.DraftApplyResult{}, model.NewError("read_only",
			"This connection is read-only — designer changes cannot be applied", "", false)
	}
	if !preview.Valid {
		first := ""
		for _, i := range preview.Issues {
			if i.Severity == "error" {
				first = i.Message
				break
			}
		}
		return preview, model.DraftApplyResult{}, model.NewError("invalid_draft",
			"Draft has validation errors — fix them before applying: "+first, "", false)
	}
	if len(preview.Statements) == 0 {
		return preview, model.DraftApplyResult{}, model.NewError("invalid_draft",
			"Draft has no changes to apply", "", false)
	}
	if preview.ConfirmText != "" && strings.TrimSpace(confirmText) != preview.ConfirmText {
		return preview, model.DraftApplyResult{}, model.NewError("confirm_required",
			"Type "+preview.ConfirmText+" to confirm the destructive changes in this draft", "", false)
	}
	start := time.Now()
	executed := 0
	exec := func(stmt string) error {
		_, err := db.ExecContext(ctx, strings.TrimSuffix(stmt, ";"))
		return err
	}
	if preview.Transactional {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return preview, model.DraftApplyResult{}, err
		}
		committed := false
		defer func() {
			if !committed {
				_ = tx.Rollback()
			}
		}()
		for _, stmt := range preview.Statements {
			if _, err := tx.ExecContext(ctx, strings.TrimSuffix(stmt, ";")); err != nil {
				return preview, model.DraftApplyResult{Statements: 0, DurationMs: time.Since(start).Milliseconds()},
					model.NewError("apply_failed", "Draft apply failed and was rolled back: "+err.Error(), stmt, false)
			}
			executed++
		}
		if err := tx.Commit(); err != nil {
			return preview, model.DraftApplyResult{}, err
		}
		committed = true
	} else {
		for _, stmt := range preview.Statements {
			if err := exec(stmt); err != nil {
				return preview, model.DraftApplyResult{Statements: executed, DurationMs: time.Since(start).Milliseconds()},
					model.NewError("apply_failed",
						fmt.Sprintf("Draft apply stopped after %d of %d statements (%s DDL implicitly commits, earlier statements remain applied): %s",
							executed, len(preview.Statements), dialect.Name(), err.Error()), stmt, false)
			}
			executed++
		}
	}
	return preview, model.DraftApplyResult{
		Statements: executed,
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}
