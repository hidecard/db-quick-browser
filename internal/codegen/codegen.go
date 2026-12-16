// Package codegen renders a table's metadata as a Laravel Eloquent
// model, a Go struct or a TypeScript interface. It is pure text
// generation from model.TableDetail plus incoming foreign keys; type
// mapping is per dialect (SQLite affinity names, MySQL COLUMN_TYPE,
// PostgreSQL format_type output).
package codegen

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"dbquickbrowser/internal/model"
)

// Generate renders detail for target laravel|go|typescript.
// dialectName is sqlite|mysql|postgres. incoming supplies hasMany
// relations (Laravel only; ignored by the other targets).
func Generate(dialectName string, detail model.TableDetail, incoming []model.IncomingFK, target string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "laravel":
		return laravelModel(dialectName, detail, incoming), nil
	case "go":
		return goStruct(dialectName, detail), nil
	case "typescript", "ts":
		return tsInterface(dialectName, detail), nil
	default:
		return "", model.NewError("invalid_codegen_target",
			"Unknown code generation target: "+target,
			"expected laravel, go or typescript", false)
	}
}

// --- Naming ---

var initialisms = map[string]string{
	"id": "ID", "url": "URL", "api": "API", "json": "JSON",
	"uuid": "UUID", "ip": "IP", "sql": "SQL", "html": "HTML",
	"http": "HTTP", "https": "HTTPS", "xml": "XML", "csv": "CSV",
}

// pascalCase converts snake_case/kebab/space names to PascalCase,
// honouring common initialisms (user_id -> UserID).
func pascalCase(name string) string {
	parts := splitName(name)
	var b strings.Builder
	for _, p := range parts {
		lower := strings.ToLower(p)
		if init, ok := initialisms[lower]; ok {
			b.WriteString(init)
			continue
		}
		b.WriteString(strings.ToUpper(lower[:1]) + lower[1:])
	}
	out := b.String()
	if out == "" {
		out = "Record"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "T" + out
	}
	return out
}

func camelCase(name string) string {
	p := pascalCase(name)
	// Keep an all-initialism name readable: ID -> id, URLValue -> urlValue.
	i := 0
	for i < len(p) && p[i] >= 'A' && p[i] <= 'Z' {
		i++
	}
	if i == len(p) {
		return strings.ToLower(p)
	}
	if i > 1 {
		return strings.ToLower(p[:i-1]) + p[i-1:]
	}
	return strings.ToLower(p[:1]) + p[1:]
}

func splitName(name string) []string {
	return strings.FieldsFunc(name, func(r rune) bool {
		return r == '_' || r == '-' || r == ' ' || r == '.'
	})
}

// singularize is a deliberately small English singularizer for table
// names (users->user, categories->category, statuses->status).
func singularize(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "ies") && len(name) > 3:
		return name[:len(name)-3] + "y"
	case strings.HasSuffix(lower, "sses"), strings.HasSuffix(lower, "xes"),
		strings.HasSuffix(lower, "zes"), strings.HasSuffix(lower, "ches"),
		strings.HasSuffix(lower, "shes"):
		return name[:len(name)-2]
	case strings.HasSuffix(lower, "ss"), strings.HasSuffix(lower, "us"),
		strings.HasSuffix(lower, "is"):
		return name
	case strings.HasSuffix(lower, "s") && len(name) > 1:
		return name[:len(name)-1]
	}
	return name
}

// className is the singular PascalCase type name for a table.
func className(table string) string {
	return pascalCase(singularize(table))
}

// --- Type classification ---

type typeClass int

const (
	classString typeClass = iota
	classText
	classInt
	classBigInt
	classFloat
	classDecimal
	classBool
	classJSON
	classUUID
	classDate
	classDateTime
	classTime
	classBlob
	classEnum
	classArray
	classUnknown
)

// classify maps a declared type from any dialect to a class. base is
// the lowercased type with size/precision stripped; scale is the second
// numeric parameter of decimal(p,s) when present.
func classify(dialectName, declared string) (class typeClass, scale int, unsigned bool) {
	t := strings.ToLower(strings.TrimSpace(declared))
	unsigned = strings.Contains(t, "unsigned")
	if strings.HasSuffix(t, "[]") {
		return classArray, 0, unsigned
	}
	base := t
	if i := strings.Index(base, "("); i >= 0 {
		params := base[i+1:]
		if j := strings.Index(params, ")"); j >= 0 {
			params = params[:j]
		}
		parts := strings.Split(params, ",")
		if len(parts) == 2 {
			if s, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
				scale = s
			}
		}
		base = strings.TrimSpace(base[:i])
	}
	base = strings.TrimSpace(strings.TrimSuffix(base, "unsigned"))
	switch base {
	case "bool", "boolean":
		return classBool, scale, unsigned
	case "tinyint":
		// MySQL tinyint(1) is the boolean convention.
		if strings.Contains(t, "tinyint(1)") {
			return classBool, scale, unsigned
		}
		return classInt, scale, unsigned
	case "smallint", "mediumint", "int", "integer", "int2", "int4",
		"smallserial", "serial", "year":
		// SQLite INTEGER is always 64-bit storage.
		if dialectName == "sqlite" && (base == "integer" || base == "int") {
			return classBigInt, scale, unsigned
		}
		return classInt, scale, unsigned
	case "bigint", "int8", "bigserial":
		return classBigInt, scale, unsigned
	case "float", "double", "double precision", "real", "float4", "float8":
		return classFloat, scale, unsigned
	case "decimal", "numeric", "money":
		return classDecimal, scale, unsigned
	case "json", "jsonb":
		return classJSON, scale, unsigned
	case "uuid":
		return classUUID, scale, unsigned
	case "date":
		return classDate, scale, unsigned
	case "datetime", "timestamp", "timestamp without time zone",
		"timestamp with time zone", "timestamptz":
		return classDateTime, scale, unsigned
	case "time", "time without time zone", "time with time zone", "timetz":
		return classTime, scale, unsigned
	case "blob", "tinyblob", "mediumblob", "longblob", "bytea",
		"binary", "varbinary":
		return classBlob, scale, unsigned
	case "enum", "set":
		return classEnum, scale, unsigned
	case "text", "tinytext", "mediumtext", "longtext", "clob":
		return classText, scale, unsigned
	case "char", "varchar", "character", "character varying", "citext",
		"inet", "cidr", "macaddr", "interval":
		return classString, scale, unsigned
	case "":
		// SQLite typeless column: BLOB affinity, treat as string.
		return classString, scale, unsigned
	}
	// SQLite affinity fallbacks for free-form declared types.
	switch {
	case strings.Contains(base, "int"):
		return classBigInt, scale, unsigned
	case strings.Contains(base, "char"), strings.Contains(base, "clob"),
		strings.Contains(base, "text"):
		return classText, scale, unsigned
	case strings.Contains(base, "blob"):
		return classBlob, scale, unsigned
	case strings.Contains(base, "real"), strings.Contains(base, "floa"),
		strings.Contains(base, "doub"):
		return classFloat, scale, unsigned
	case strings.Contains(base, "bool"):
		return classBool, scale, unsigned
	case strings.Contains(base, "date"), strings.Contains(base, "time"):
		return classDateTime, scale, unsigned
	}
	return classUnknown, scale, unsigned
}

func nullable(col model.ColumnInfo) bool {
	return !col.NotNull && !col.PK
}

func header(dialectName, table, comment string) string {
	return fmt.Sprintf("%s Generated by Database Engineering Studio from table %q (%s). Review before use.\n",
		comment, table, dialectName)
}

// --- Laravel ---

func laravelModel(dialectName string, detail model.TableDetail, incoming []model.IncomingFK) string {
	class := className(detail.Table.Name)
	belongsTo, hasMany := laravelRelations(detail, incoming)

	var b strings.Builder
	b.WriteString("<?php\n\n")
	b.WriteString(header(dialectName, detail.Table.Name, "//"))
	b.WriteString("\nnamespace App\\Models;\n\n")
	b.WriteString("use Illuminate\\Database\\Eloquent\\Model;\n")
	if len(belongsTo) > 0 {
		b.WriteString("use Illuminate\\Database\\Eloquent\\Relations\\BelongsTo;\n")
	}
	if len(hasMany) > 0 {
		b.WriteString("use Illuminate\\Database\\Eloquent\\Relations\\HasMany;\n")
	}
	b.WriteString("\nclass " + class + " extends Model\n{\n")
	b.WriteString("    protected $table = '" + detail.Table.Name + "';\n")

	// Fillable: everything except the PK and Eloquent timestamps.
	var fillable []string
	hasCreated, hasUpdated := false, false
	for _, col := range detail.Columns {
		switch col.Name {
		case "created_at":
			hasCreated = true
			continue
		case "updated_at":
			hasUpdated = true
			continue
		}
		if col.PK {
			continue
		}
		fillable = append(fillable, col.Name)
	}
	if len(fillable) == 0 {
		for _, col := range detail.Columns {
			if !col.PK {
				fillable = append(fillable, col.Name)
			}
		}
	}
	b.WriteString("\n    protected $fillable = [\n")
	for _, name := range fillable {
		b.WriteString("        '" + name + "',\n")
	}
	b.WriteString("    ];\n")

	if !(hasCreated && hasUpdated) {
		b.WriteString("\n    public $timestamps = false;\n")
	}

	// Casts (timestamps are cast by Eloquent itself).
	var casts []string
	for _, col := range detail.Columns {
		if col.Name == "created_at" || col.Name == "updated_at" {
			continue
		}
		if cast := laravelCast(dialectName, col); cast != "" {
			casts = append(casts, fmt.Sprintf("        '%s' => '%s',", col.Name, cast))
		}
	}
	if len(casts) > 0 {
		b.WriteString("\n    protected $casts = [\n")
		b.WriteString(strings.Join(casts, "\n") + "\n")
		b.WriteString("    ];\n")
	}

	for _, rel := range append(belongsTo, hasMany...) {
		b.WriteString("\n" + rel)
	}
	b.WriteString("}\n")
	return b.String()
}

func laravelCast(dialectName string, col model.ColumnInfo) string {
	class, scale, _ := classify(dialectName, col.Type)
	switch class {
	case classBool:
		return "boolean"
	case classInt, classBigInt:
		if col.PK {
			return "" // Eloquent increments/casts the key itself.
		}
		return "integer"
	case classFloat:
		return "float"
	case classDecimal:
		if scale <= 0 {
			scale = 2
		}
		return "decimal:" + strconv.Itoa(scale)
	case classJSON, classArray:
		return "array"
	case classDate:
		return "date"
	case classDateTime:
		return "datetime"
	}
	return ""
}

// laravelRelations builds belongsTo methods from the table's own FKs
// and hasMany methods from incoming FKs. Composite FKs cannot be a
// single Eloquent relation and are emitted as a comment instead.
func laravelRelations(detail model.TableDetail, incoming []model.IncomingFK) (belongsTo, hasMany []string) {
	used := map[string]int{}
	methodName := func(base string) string {
		used[base]++
		if used[base] == 1 {
			return base
		}
		return base + strconv.Itoa(used[base])
	}

	// Group outgoing FKs by constraint ID, preserving order.
	var order []int
	byID := map[int][]model.FKInfo{}
	for _, fk := range detail.ForeignKeys {
		if _, ok := byID[fk.ID]; !ok {
			order = append(order, fk.ID)
		}
		byID[fk.ID] = append(byID[fk.ID], fk)
	}
	for _, id := range order {
		fks := byID[id]
		if len(fks) != 1 {
			cols := make([]string, len(fks))
			for i, fk := range fks {
				cols[i] = fk.FromColumn
			}
			belongsTo = append(belongsTo, fmt.Sprintf(
				"    // Composite foreign key (%s) -> %s: no single Eloquent relation.\n",
				strings.Join(cols, ", "), fks[0].ToTable))
			continue
		}
		fk := fks[0]
		name := strings.TrimSuffix(fk.FromColumn, "_id")
		if name == fk.FromColumn || name == "" {
			name = singularize(fk.ToTable)
		}
		method := methodName(camelCase(name))
		args := className(fk.ToTable) + "::class, '" + fk.FromColumn + "'"
		if fk.ToColumn != "" && fk.ToColumn != "id" {
			args += ", '" + fk.ToColumn + "'"
		}
		belongsTo = append(belongsTo, fmt.Sprintf(
			"    public function %s(): BelongsTo\n    {\n        return $this->belongsTo(%s);\n    }\n",
			method, args))
	}

	// Incoming FKs grouped by child table+column (one hasMany each).
	sorted := append([]model.IncomingFK(nil), incoming...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].FromTable != sorted[j].FromTable {
			return sorted[i].FromTable < sorted[j].FromTable
		}
		return sorted[i].FromColumn < sorted[j].FromColumn
	})
	seen := map[string]bool{}
	for _, fk := range sorted {
		key := fk.FromTable + "." + fk.FromColumn
		if seen[key] {
			continue
		}
		seen[key] = true
		method := methodName(camelCase(fk.FromTable))
		args := className(fk.FromTable) + "::class, '" + fk.FromColumn + "'"
		if fk.ToColumn != "" && fk.ToColumn != "id" {
			args += ", '" + fk.ToColumn + "'"
		}
		hasMany = append(hasMany, fmt.Sprintf(
			"    public function %s(): HasMany\n    {\n        return $this->hasMany(%s);\n    }\n",
			method, args))
	}
	return belongsTo, hasMany
}

// --- Go ---

func goStruct(dialectName string, detail model.TableDetail) string {
	needsTime, needsJSON := false, false
	type field struct{ name, typ, col, comment string }
	fields := make([]field, 0, len(detail.Columns))
	maxName, maxType := 0, 0
	for _, col := range detail.Columns {
		typ, comment := goType(dialectName, col)
		if strings.Contains(typ, "time.Time") {
			needsTime = true
		}
		if strings.Contains(typ, "json.RawMessage") {
			needsJSON = true
		}
		f := field{name: pascalCase(col.Name), typ: typ, col: col.Name, comment: comment}
		if len(f.name) > maxName {
			maxName = len(f.name)
		}
		if len(f.typ) > maxType {
			maxType = len(f.typ)
		}
		fields = append(fields, f)
	}

	var b strings.Builder
	b.WriteString(header(dialectName, detail.Table.Name, "//"))
	b.WriteString("package models\n")
	if needsTime || needsJSON {
		b.WriteString("\nimport (\n")
		if needsJSON {
			b.WriteString("\t\"encoding/json\"\n")
		}
		if needsTime {
			b.WriteString("\t\"time\"\n")
		}
		b.WriteString(")\n")
	}
	b.WriteString("\ntype " + className(detail.Table.Name) + " struct {\n")
	for _, f := range fields {
		line := fmt.Sprintf("\t%-*s %-*s `db:\"%s\" json:\"%s\"`",
			maxName, f.name, maxType, f.typ, f.col, f.col)
		if f.comment != "" {
			line += " // " + f.comment
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// goType maps a column to a Go type. Nullable columns are pointers
// (except []byte / json.RawMessage / any, which are already nil-able).
// DECIMAL is string to keep exact precision without a decimal
// dependency; UUID is string for the same reason.
func goType(dialectName string, col model.ColumnInfo) (string, string) {
	class, _, unsigned := classify(dialectName, col.Type)
	var typ, comment string
	switch class {
	case classBool:
		typ = "bool"
	case classInt:
		typ = "int"
		if unsigned {
			typ = "uint"
		}
	case classBigInt:
		typ = "int64"
		if unsigned {
			typ = "uint64"
		}
	case classFloat:
		typ = "float64"
	case classDecimal:
		typ = "string"
		comment = "decimal, exact text form"
	case classJSON:
		typ = "json.RawMessage"
	case classUUID:
		typ = "string"
		comment = "uuid"
	case classDate, classDateTime:
		typ = "time.Time"
	case classBlob:
		typ = "[]byte"
	case classArray:
		typ = "[]string"
		comment = "array column; element type may differ"
	case classUnknown:
		typ = "any"
		comment = "unrecognised type: " + col.Type
	default: // string, text, time, enum
		typ = "string"
	}
	if nullable(col) {
		switch typ {
		case "[]byte", "json.RawMessage", "any":
			// Already nil-able.
		default:
			typ = "*" + typ
		}
	}
	return typ, comment
}

// --- TypeScript ---

func tsInterface(dialectName string, detail model.TableDetail) string {
	var b strings.Builder
	b.WriteString(header(dialectName, detail.Table.Name, "//"))
	b.WriteString("export interface " + className(detail.Table.Name) + " {\n")
	for _, col := range detail.Columns {
		typ, comment := tsType(dialectName, col)
		if nullable(col) {
			typ += " | null"
		}
		prop := col.Name
		if !isTSIdent(prop) {
			prop = strconv.Quote(prop)
		}
		line := "  " + prop + ": " + typ + ";"
		if comment != "" {
			line += " // " + comment
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("}\n")
	return b.String()
}

func isTSIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		ok := c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(i > 0 && c >= '0' && c <= '9')
		if !ok {
			return false
		}
	}
	return true
}

func tsType(dialectName string, col model.ColumnInfo) (string, string) {
	class, _, _ := classify(dialectName, col.Type)
	switch class {
	case classBool:
		return "boolean", ""
	case classInt, classBigInt, classFloat:
		return "number", ""
	case classDecimal:
		return "string", "decimal, exact text form"
	case classJSON:
		return "unknown", "json"
	case classUUID:
		return "string", "uuid"
	case classDate, classDateTime, classTime:
		return "string", "ISO date/time text"
	case classBlob:
		return "string", "base64-encoded blob"
	case classArray:
		return "string[]", "array column; element type may differ"
	case classUnknown:
		return "unknown", "unrecognised type: " + col.Type
	default:
		return "string", ""
	}
}
