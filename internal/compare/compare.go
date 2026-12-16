// Package compare builds the read-only ERD payload for one session
// and diffs two sessions' schemas.
//
// Compare direction (also documented on model.SchemaDiff): source is
// session A, target is session B. The diff describes what B needs to
// match A, and MigrationSQL previews statements that would transform
// B into A. MigrationSQL is preview-only — nothing in this package
// (or the app) ever executes it, and destructive changes (drops,
// type changes) are emitted as comments, never as runnable SQL.
package compare

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
)

// MaxERDTables caps the ERD payload so a huge schema cannot flood the
// Wails bridge. ERDData.Truncated reports when the cap cut the list.
const MaxERDTables = 500

// ERD loads columns + foreign keys for every table/view (through the
// schema cache) up to MaxERDTables.
func ERD(ctx context.Context, svc *schema.Service) (model.ERDData, error) {
	tables, err := svc.Tables(ctx)
	if err != nil {
		return model.ERDData{}, err
	}
	data := model.ERDData{
		Tables:      []model.ERDTable{},
		TotalTables: len(tables),
		Truncated:   len(tables) > MaxERDTables,
	}
	limit := len(tables)
	if limit > MaxERDTables {
		limit = MaxERDTables
	}
	for _, table := range tables[:limit] {
		detail, err := svc.Describe(ctx, table.Name)
		if err != nil {
			return model.ERDData{}, err
		}
		data.Tables = append(data.Tables, model.ERDTable{
			Name:        detail.Table.Name,
			Type:        detail.Table.Type,
			Columns:     nonNilColumns(detail.Columns),
			ForeignKeys: nonNilFKs(detail.ForeignKeys),
		})
	}
	return data, nil
}

func nonNilColumns(cols []model.ColumnInfo) []model.ColumnInfo {
	if cols == nil {
		return []model.ColumnInfo{}
	}
	return cols
}

func nonNilFKs(fks []model.FKInfo) []model.FKInfo {
	if fks == nil {
		return []model.FKInfo{}
	}
	return fks
}

// snapshot is one session's full schema metadata.
type snapshot struct {
	details map[string]model.TableDetail // by lower-cased table name
	names   []string                     // canonical names, sorted
}

func loadSnapshot(ctx context.Context, svc *schema.Service) (snapshot, error) {
	tables, err := svc.Tables(ctx)
	if err != nil {
		return snapshot{}, err
	}
	snap := snapshot{details: map[string]model.TableDetail{}}
	for _, table := range tables {
		detail, err := svc.Describe(ctx, table.Name)
		if err != nil {
			return snapshot{}, err
		}
		snap.details[strings.ToLower(table.Name)] = detail
		snap.names = append(snap.names, table.Name)
	}
	sort.Strings(snap.names)
	return snap, nil
}

// Compare diffs source A against target B. targetDialect quotes
// identifiers in MigrationSQL (the SQL would run on B); column types
// are copied from A verbatim, so cross-dialect compares can produce
// types B does not understand — the header comment says so.
func Compare(ctx context.Context, sourceSvc, targetSvc *schema.Service,
	targetDialect drivers.Dialect) (model.SchemaDiff, error) {

	source, err := loadSnapshot(ctx, sourceSvc)
	if err != nil {
		return model.SchemaDiff{}, err
	}
	target, err := loadSnapshot(ctx, targetSvc)
	if err != nil {
		return model.SchemaDiff{}, err
	}
	return diffSnapshots(source, target, targetDialect), nil
}

// Capture loads every table/view detail of one session, sorted by
// name — the payload stored in a schema snapshot. Metadata only.
func Capture(ctx context.Context, svc *schema.Service) ([]model.TableDetail, error) {
	snap, err := loadSnapshot(ctx, svc)
	if err != nil {
		return nil, err
	}
	details := make([]model.TableDetail, 0, len(snap.names))
	for _, name := range snap.names {
		details = append(details, snap.details[strings.ToLower(name)])
	}
	return details, nil
}

// DiffDetails diffs two captured schemas with the same direction and
// migration preview as Compare (source A = desired, target B = what
// changes). Stored snapshots reuse it, so a snapshot diff and a live
// compare of the same schemas agree exactly.
func DiffDetails(sourceDetails, targetDetails []model.TableDetail,
	targetDialect drivers.Dialect) model.SchemaDiff {
	return diffSnapshots(detailsSnapshot(sourceDetails),
		detailsSnapshot(targetDetails), targetDialect)
}

func detailsSnapshot(details []model.TableDetail) snapshot {
	snap := snapshot{details: map[string]model.TableDetail{}}
	for _, detail := range details {
		snap.details[strings.ToLower(detail.Table.Name)] = detail
		snap.names = append(snap.names, detail.Table.Name)
	}
	sort.Strings(snap.names)
	return snap
}

// HashDetails is the SHA-256 of the canonical schema JSON: tables
// sorted by name, indexes/FKs sorted by signature, row estimates and
// editability excluded (they are not schema). Identical schemas hash
// identically regardless of capture order; any column/index/FK change
// changes the hash.
func HashDetails(details []model.TableDetail) string {
	type canonTable struct {
		Name    string             `json:"name"`
		Type    string             `json:"type"`
		SQL     string             `json:"sql,omitempty"`
		Columns []model.ColumnInfo `json:"columns"`
		Indexes []model.IndexInfo  `json:"indexes"`
		FKs     []model.FKInfo     `json:"foreignKeys"`
	}
	sorted := append([]model.TableDetail{}, details...)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].Table.Name) < strings.ToLower(sorted[j].Table.Name)
	})
	canon := make([]canonTable, 0, len(sorted))
	for _, d := range sorted {
		indexes := append([]model.IndexInfo{}, d.Indexes...)
		sort.Slice(indexes, func(i, j int) bool { return indexSignature(indexes[i]) < indexSignature(indexes[j]) })
		fks := append([]model.FKInfo{}, d.ForeignKeys...)
		sort.Slice(fks, func(i, j int) bool { return fkSignature(fks[i]) < fkSignature(fks[j]) })
		cols := d.Columns
		if cols == nil {
			cols = []model.ColumnInfo{}
		}
		if indexes == nil {
			indexes = []model.IndexInfo{}
		}
		if fks == nil {
			fks = []model.FKInfo{}
		}
		canon = append(canon, canonTable{
			Name: d.Table.Name, Type: d.Table.Type, SQL: d.Table.SQL,
			Columns: cols, Indexes: indexes, FKs: fks,
		})
	}
	encoded, _ := json.Marshal(canon)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func diffSnapshots(source, target snapshot, targetDialect drivers.Dialect) model.SchemaDiff {
	diff := model.SchemaDiff{
		SourceTables:    len(source.names),
		TargetTables:    len(target.names),
		TablesAdded:     []string{},
		TablesRemoved:   []string{},
		TablesChanged:   []model.TableDiff{},
		RoutinesAdded:   []model.RoutineInfo{},
		RoutinesRemoved: []model.RoutineInfo{},
	}
	for _, name := range source.names {
		if _, ok := target.details[strings.ToLower(name)]; !ok {
			diff.TablesAdded = append(diff.TablesAdded, name)
		}
	}
	for _, name := range target.names {
		if _, ok := source.details[strings.ToLower(name)]; !ok {
			diff.TablesRemoved = append(diff.TablesRemoved, name)
		}
	}
	for _, name := range source.names {
		targetDetail, ok := target.details[strings.ToLower(name)]
		if !ok {
			continue
		}
		tableDiff := diffTable(source.details[strings.ToLower(name)], targetDetail)
		if tableDiff != nil {
			diff.TablesChanged = append(diff.TablesChanged, *tableDiff)
		}
	}
	diff.MigrationSQL = migrationSQL(diff, source, targetDialect)
	return diff
}

// diffTable returns nil when the two definitions match.
func diffTable(source, target model.TableDetail) *model.TableDiff {
	td := model.TableDiff{
		Name:               source.Table.Name,
		ColumnsAdded:       []model.ColumnInfo{},
		ColumnsRemoved:     []model.ColumnInfo{},
		ColumnsChanged:     []model.ColumnChange{},
		IndexesAdded:       []model.IndexInfo{},
		IndexesRemoved:     []model.IndexInfo{},
		ForeignKeysAdded:   []model.FKInfo{},
		ForeignKeysRemoved: []model.FKInfo{},
	}
	targetCols := map[string]model.ColumnInfo{}
	for _, col := range target.Columns {
		targetCols[strings.ToLower(col.Name)] = col
	}
	sourceCols := map[string]bool{}
	for _, col := range source.Columns {
		sourceCols[strings.ToLower(col.Name)] = true
		other, ok := targetCols[strings.ToLower(col.Name)]
		if !ok {
			td.ColumnsAdded = append(td.ColumnsAdded, col)
			continue
		}
		if normalizeType(col.Type) != normalizeType(other.Type) ||
			col.NotNull != other.NotNull ||
			col.HasDefault != other.HasDefault ||
			(col.HasDefault && normalizeDefault(col.DefaultValue) != normalizeDefault(other.DefaultValue)) {
			td.ColumnsChanged = append(td.ColumnsChanged, model.ColumnChange{
				Name:          col.Name,
				SourceType:    col.Type,
				TargetType:    other.Type,
				SourceNotNull: col.NotNull,
				TargetNotNull: other.NotNull,
				SourceDefault: col.DefaultValue,
				TargetDefault: other.DefaultValue,
				HasSourceDflt: col.HasDefault,
				HasTargetDflt: other.HasDefault,
			})
		}
	}
	for _, col := range target.Columns {
		if !sourceCols[strings.ToLower(col.Name)] {
			td.ColumnsRemoved = append(td.ColumnsRemoved, col)
		}
	}

	td.IndexesAdded, td.IndexesRemoved = diffIndexes(source.Indexes, target.Indexes)
	td.ForeignKeysAdded, td.ForeignKeysRemoved = diffFKs(source.ForeignKeys, target.ForeignKeys)

	// Studio Phase 5: view definition / object-type change. Only
	// compared when at least one side exposes a definition; two
	// empty definitions are not claimed equal-or-different.
	if source.Table.Type != target.Table.Type ||
		((source.Table.Type == "view" || target.Table.Type == "view") &&
			normalizeViewSQL(source.Table.SQL) != normalizeViewSQL(target.Table.SQL) &&
			(source.Table.SQL != "" || target.Table.SQL != "")) {
		td.ViewChanged = true
		td.SourceType = source.Table.Type
		td.TargetType = target.Table.Type
		td.SourceSQL = source.Table.SQL
		td.TargetSQL = target.Table.SQL
	}
	td.SourcePK = pkColumns(source.Columns)
	td.TargetPK = pkColumns(target.Columns)
	if !sameStrings(td.SourcePK, td.TargetPK) {
		td.PKChanged = true
	} else {
		td.SourcePK, td.TargetPK = nil, nil
	}

	if len(td.ColumnsAdded) == 0 && len(td.ColumnsRemoved) == 0 &&
		len(td.ColumnsChanged) == 0 && len(td.IndexesAdded) == 0 &&
		len(td.IndexesRemoved) == 0 && len(td.ForeignKeysAdded) == 0 &&
		len(td.ForeignKeysRemoved) == 0 && !td.ViewChanged && !td.PKChanged {
		return nil
	}
	return &td
}

// normalizeType folds spelling variants that mean the same type, so
// INT vs INTEGER (or bool vs boolean) is not reported as a change.
// Length/precision stays significant: varchar(100) != varchar(255).
func normalizeType(typ string) string {
	t := strings.ToLower(strings.Join(strings.Fields(typ), " "))
	replacements := []struct{ from, to string }{
		{"character varying", "varchar"},
		{"double precision", "double"},
		{"timestamp without time zone", "timestamp"},
		{"timestamp with time zone", "timestamptz"},
		{"boolean", "bool"},
		{"integer", "int"},
		{"int4", "int"},
		{"int8", "bigint"},
		{"float8", "double"},
		{"float4", "real"},
	}
	for _, r := range replacements {
		t = strings.ReplaceAll(t, r.from, r.to)
	}
	// MySQL display widths (int(11)) carry no meaning.
	if strings.HasPrefix(t, "int(") || strings.HasPrefix(t, "bigint(") ||
		strings.HasPrefix(t, "tinyint(") {
		if i := strings.Index(t, ")"); i >= 0 {
			t = t[:strings.Index(t, "(")] + t[i+1:]
		}
	}
	return strings.TrimSpace(t)
}

func normalizeDefault(value string) string {
	v := strings.TrimSpace(value)
	v = strings.Trim(v, "()")
	return strings.ToLower(v)
}

func indexSignature(ix model.IndexInfo) string {
	cols := make([]string, len(ix.Columns))
	for i, c := range ix.Columns {
		cols[i] = strings.ToLower(c)
	}
	unique := "0"
	if ix.Unique {
		unique = "1"
	}
	return strings.ToLower(ix.Name) + "|" + unique + "|" + strings.Join(cols, ",")
}

// diffIndexes compares by name+uniqueness+columns signature: a renamed
// index shows as one removal plus one addition.
func diffIndexes(source, target []model.IndexInfo) (added, removed []model.IndexInfo) {
	added, removed = []model.IndexInfo{}, []model.IndexInfo{}
	targetSigs := map[string]bool{}
	for _, ix := range target {
		targetSigs[indexSignature(ix)] = true
	}
	sourceSigs := map[string]bool{}
	for _, ix := range source {
		sourceSigs[indexSignature(ix)] = true
		if !targetSigs[indexSignature(ix)] {
			added = append(added, ix)
		}
	}
	for _, ix := range target {
		if !sourceSigs[indexSignature(ix)] {
			removed = append(removed, ix)
		}
	}
	return added, removed
}

func fkSignature(fk model.FKInfo) string {
	return strings.ToLower(fk.FromColumn) + "->" +
		strings.ToLower(fk.ToTable) + "." + strings.ToLower(fk.ToColumn) +
		"|" + strings.ToUpper(fk.OnUpdate) + "|" + strings.ToUpper(fk.OnDelete)
}

// diffFKs compares by column-mapping signature (constraint names are
// not in the metadata, so they cannot be compared).
func diffFKs(source, target []model.FKInfo) (added, removed []model.FKInfo) {
	added, removed = []model.FKInfo{}, []model.FKInfo{}
	targetSigs := map[string]bool{}
	for _, fk := range target {
		targetSigs[fkSignature(fk)] = true
	}
	sourceSigs := map[string]bool{}
	for _, fk := range source {
		sourceSigs[fkSignature(fk)] = true
		if !targetSigs[fkSignature(fk)] {
			added = append(added, fk)
		}
	}
	for _, fk := range target {
		if !sourceSigs[fkSignature(fk)] {
			removed = append(removed, fk)
		}
	}
	return added, removed
}

// --- Migration preview SQL ---

func migrationSQL(diff model.SchemaDiff, source snapshot, d drivers.Dialect) string {
	var b strings.Builder
	b.WriteString("-- Schema compare migration PREVIEW — generated by Database Engineering Studio.\n")
	b.WriteString("-- Direction: transform target (session B) to match source (session A).\n")
	b.WriteString("-- This SQL is never executed by the app. Review every statement,\n")
	b.WriteString("-- back up first, and run it yourself if you agree with it.\n")
	b.WriteString("-- Destructive changes (drops, type changes) are comments only.\n")
	b.WriteString("-- Column types are copied from the source verbatim; cross-dialect\n")
	b.WriteString("-- compares may need manual type translation.\n\n")

	if len(diff.TablesAdded) == 0 && len(diff.TablesRemoved) == 0 && len(diff.TablesChanged) == 0 {
		b.WriteString("-- No differences: the schemas match.\n")
		return b.String()
	}

	for _, name := range diff.TablesAdded {
		detail := source.details[strings.ToLower(name)]
		if detail.Table.Type == "view" {
			if detail.Table.SQL != "" {
				b.WriteString(detail.Table.SQL + ";\n\n")
			} else {
				fmt.Fprintf(&b, "-- View %s exists in source but not target; its definition\n-- is not available from metadata, recreate it manually.\n\n", name)
			}
			continue
		}
		b.WriteString(createTableSQL(d, detail) + "\n")
		for _, stmt := range indexStatements(d, detail, detail.Indexes) {
			b.WriteString(stmt + "\n")
		}
		b.WriteString("\n")
	}

	for _, td := range diff.TablesChanged {
		detail := source.details[strings.ToLower(td.Name)]
		fmt.Fprintf(&b, "-- Table %s\n", td.Name)
		for _, col := range td.ColumnsAdded {
			stmt := "ALTER TABLE " + d.QuoteIdent(td.Name) + " ADD COLUMN " + columnDef(d, col) + ";"
			if col.NotNull && !col.HasDefault {
				stmt += " -- WARNING: NOT NULL without a default fails on a non-empty table"
			}
			b.WriteString(stmt + "\n")
		}
		for _, change := range td.ColumnsChanged {
			fmt.Fprintf(&b, "-- Column %s.%s differs: source %s%s, target %s%s. Type/nullability changes are not generated; alter manually if intended.\n",
				td.Name, change.Name,
				change.SourceType, notNullSuffix(change.SourceNotNull),
				change.TargetType, notNullSuffix(change.TargetNotNull))
		}
		for _, col := range td.ColumnsRemoved {
			fmt.Fprintf(&b, "-- Column %s.%s exists in target but not source (drop manually if intended: ALTER TABLE %s DROP COLUMN %s;)\n",
				td.Name, col.Name, d.QuoteIdent(td.Name), d.QuoteIdent(col.Name))
		}
		for _, stmt := range indexStatements(d, detail, td.IndexesAdded) {
			b.WriteString(stmt + "\n")
		}
		for _, ix := range td.IndexesRemoved {
			fmt.Fprintf(&b, "-- Index %s on %s exists in target but not source (drop manually if intended)\n",
				ix.Name, td.Name)
		}
		for _, stmt := range fkStatements(d, td.Name, td.ForeignKeysAdded) {
			b.WriteString(stmt + "\n")
		}
		for _, fk := range td.ForeignKeysRemoved {
			fmt.Fprintf(&b, "-- Foreign key %s.%s -> %s.%s exists in target but not source (drop manually if intended)\n",
				td.Name, fk.FromColumn, fk.ToTable, fk.ToColumn)
		}
		if td.ViewChanged {
			fmt.Fprintf(&b, "-- %s definition/type differs (source %s, target %s); recreate manually from the source definition.\n",
				td.Name, td.SourceType, td.TargetType)
		}
		if td.PKChanged {
			fmt.Fprintf(&b, "-- Primary key of %s differs: source (%s), target (%s); alter manually if intended.\n",
				td.Name, strings.Join(td.SourcePK, ", "), strings.Join(td.TargetPK, ", "))
		}
		b.WriteString("\n")
	}

	for _, name := range diff.TablesRemoved {
		fmt.Fprintf(&b, "-- Table %s exists in target but not source (drop manually if intended: DROP TABLE %s;)\n",
			name, d.QuoteIdent(name))
	}
	return b.String()
}

func notNullSuffix(notNull bool) string {
	if notNull {
		return " NOT NULL"
	}
	return ""
}

// columnDef renders "name TYPE [DEFAULT x] [NOT NULL]".
func columnDef(d drivers.Dialect, col model.ColumnInfo) string {
	typ := col.Type
	if typ == "" {
		typ = "TEXT"
	}
	def := d.QuoteIdent(col.Name) + " " + typ
	if col.HasDefault && col.DefaultValue != "" {
		def += " DEFAULT " + col.DefaultValue
	}
	if col.NotNull {
		def += " NOT NULL"
	}
	return def
}

// createTableSQL reconstructs CREATE TABLE from metadata: columns,
// primary key and foreign-key clauses. Check constraints, triggers
// and generated columns are not in the metadata and are not emitted.
func createTableSQL(d drivers.Dialect, detail model.TableDetail) string {
	var lines []string
	var pk []model.ColumnInfo
	for _, col := range detail.Columns {
		lines = append(lines, "    "+columnDef(d, col))
		if col.PK {
			pk = append(pk, col)
		}
	}
	if len(pk) > 0 {
		sort.SliceStable(pk, func(i, j int) bool { return pk[i].PKPosition < pk[j].PKPosition })
		names := make([]string, len(pk))
		for i, col := range pk {
			names[i] = d.QuoteIdent(col.Name)
		}
		lines = append(lines, "    PRIMARY KEY ("+strings.Join(names, ", ")+")")
	}
	lines = append(lines, fkClauses(d, detail.ForeignKeys)...)
	return "CREATE TABLE " + d.QuoteIdent(detail.Table.Name) + " (\n" +
		strings.Join(lines, ",\n") + "\n);"
}

// fkClauses groups FK column mappings by constraint ID into inline
// FOREIGN KEY clauses.
func fkClauses(d drivers.Dialect, fks []model.FKInfo) []string {
	var order []int
	byID := map[int][]model.FKInfo{}
	for _, fk := range fks {
		if _, ok := byID[fk.ID]; !ok {
			order = append(order, fk.ID)
		}
		byID[fk.ID] = append(byID[fk.ID], fk)
	}
	var clauses []string
	for _, id := range order {
		group := byID[id]
		from := make([]string, len(group))
		to := make([]string, len(group))
		for i, fk := range group {
			from[i] = d.QuoteIdent(fk.FromColumn)
			to[i] = d.QuoteIdent(fk.ToColumn)
		}
		clause := "    FOREIGN KEY (" + strings.Join(from, ", ") + ") REFERENCES " +
			d.QuoteIdent(group[0].ToTable) + " (" + strings.Join(to, ", ") + ")"
		clause += fkActionClause("ON UPDATE", group[0].OnUpdate)
		clause += fkActionClause("ON DELETE", group[0].OnDelete)
		clauses = append(clauses, clause)
	}
	return clauses
}

func fkActionClause(prefix, action string) string {
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case "CASCADE", "RESTRICT", "SET NULL", "SET DEFAULT":
		return " " + prefix + " " + strings.ToUpper(strings.TrimSpace(action))
	}
	return ""
}

// indexStatements renders CREATE INDEX for the given indexes,
// skipping primary-key backing indexes (PostgreSQL <table>_pkey,
// MySQL PRIMARY) and expression indexes with no columns.
func indexStatements(d drivers.Dialect, detail model.TableDetail, indexes []model.IndexInfo) []string {
	var pkCols []string
	for _, col := range detail.Columns {
		if col.PK {
			pkCols = append(pkCols, col.Name)
		}
	}
	var stmts []string
	for _, ix := range indexes {
		if len(ix.Columns) == 0 {
			stmts = append(stmts, fmt.Sprintf(
				"-- Index %s on %s has no plain columns (expression index?); recreate manually",
				ix.Name, detail.Table.Name))
			continue
		}
		if ix.Name == "PRIMARY" ||
			(ix.Unique && sameStrings(ix.Columns, pkCols) && strings.HasSuffix(ix.Name, "_pkey")) {
			continue
		}
		unique := ""
		if ix.Unique {
			unique = "UNIQUE "
		}
		cols := make([]string, len(ix.Columns))
		for i, c := range ix.Columns {
			cols[i] = d.QuoteIdent(c)
		}
		stmts = append(stmts, "CREATE "+unique+"INDEX "+d.QuoteIdent(ix.Name)+
			" ON "+d.QuoteIdent(detail.Table.Name)+" ("+strings.Join(cols, ", ")+");")
	}
	return stmts
}

func sameStrings(a, b []string) bool {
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

// fkStatements renders ALTER TABLE ... ADD CONSTRAINT for added FKs
// (grouped by ID). SQLite cannot add FKs after creation, so there it
// is a comment.
func fkStatements(d drivers.Dialect, table string, fks []model.FKInfo) []string {
	if len(fks) == 0 {
		return nil
	}
	if d.Name() == "sqlite" {
		var stmts []string
		for _, fk := range fks {
			stmts = append(stmts, fmt.Sprintf(
				"-- Foreign key %s.%s -> %s.%s is in source but not target; SQLite cannot add foreign keys to an existing table (recreate the table manually)",
				table, fk.FromColumn, fk.ToTable, fk.ToColumn))
		}
		return stmts
	}
	var order []int
	byID := map[int][]model.FKInfo{}
	for _, fk := range fks {
		if _, ok := byID[fk.ID]; !ok {
			order = append(order, fk.ID)
		}
		byID[fk.ID] = append(byID[fk.ID], fk)
	}
	var stmts []string
	for _, id := range order {
		group := byID[id]
		from := make([]string, len(group))
		to := make([]string, len(group))
		for i, fk := range group {
			from[i] = d.QuoteIdent(fk.FromColumn)
			to[i] = d.QuoteIdent(fk.ToColumn)
		}
		constraint := fmt.Sprintf("fk_%s_%s", table, group[0].FromColumn)
		stmt := "ALTER TABLE " + d.QuoteIdent(table) + " ADD CONSTRAINT " +
			d.QuoteIdent(constraint) + " FOREIGN KEY (" + strings.Join(from, ", ") +
			") REFERENCES " + d.QuoteIdent(group[0].ToTable) +
			" (" + strings.Join(to, ", ") + ")"
		stmt += fkActionClause("ON UPDATE", group[0].OnUpdate)
		stmt += fkActionClause("ON DELETE", group[0].OnDelete)
		stmts = append(stmts, stmt+";")
	}
	return stmts
}

// --- Studio Phase 5 helpers ---

func normalizeViewSQL(sql string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSuffix(strings.TrimSpace(sql), ";")), " "))
}

func pkColumns(cols []model.ColumnInfo) []string {
	var pk []model.ColumnInfo
	for _, c := range cols {
		if c.PK {
			pk = append(pk, c)
		}
	}
	sort.SliceStable(pk, func(i, j int) bool { return pk[i].PKPosition < pk[j].PKPosition })
	names := []string{}
	for _, c := range pk {
		names = append(names, c.Name)
	}
	return names
}

// DiffRoutines diffs routine inventories by kind+name+table. Bodies
// are not introspected, so this detects added/removed routines only.
func DiffRoutines(source, target []model.RoutineInfo) (added, removed []model.RoutineInfo) {
	added, removed = []model.RoutineInfo{}, []model.RoutineInfo{}
	key := func(r model.RoutineInfo) string {
		return strings.ToLower(r.Kind + "|" + r.Name + "|" + r.Table)
	}
	targetKeys := map[string]bool{}
	for _, r := range target {
		targetKeys[key(r)] = true
	}
	sourceKeys := map[string]bool{}
	for _, r := range source {
		sourceKeys[key(r)] = true
		if !targetKeys[key(r)] {
			added = append(added, r)
		}
	}
	for _, r := range target {
		if !sourceKeys[key(r)] {
			removed = append(removed, r)
		}
	}
	return added, removed
}

// Exported SQL builders reused by the migration generator
// (internal/migrations) so preview and executable plans agree.
func CreateTableSQL(d drivers.Dialect, detail model.TableDetail) string {
	return createTableSQL(d, detail)
}
func ColumnDef(d drivers.Dialect, col model.ColumnInfo) string { return columnDef(d, col) }
func IndexStatements(d drivers.Dialect, detail model.TableDetail, indexes []model.IndexInfo) []string {
	return indexStatements(d, detail, indexes)
}
func FKStatements(d drivers.Dialect, table string, fks []model.FKInfo) []string {
	return fkStatements(d, table, fks)
}
