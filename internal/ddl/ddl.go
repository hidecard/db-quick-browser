// Package ddl implements the structured table designer. The frontend
// sends column/index/FK descriptions only; this package validates them
// against per-dialect type allowlists, generates DDL, and applies it in
// a transaction where the dialect supports transactional DDL.
package ddl

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

var identRe = regexp.MustCompile(`^[^\x00]{1,128}$`)

// Types returns the designer type list for a dialect (also used by UI
// documentation/tests; the frontend mirrors these labels).
func Types(dialect string) []string {
	switch dialect {
	case "postgres":
		return []string{"BIGINT", "INTEGER", "SMALLINT", "BOOLEAN", "TEXT", "VARCHAR", "CHAR", "NUMERIC", "DOUBLE PRECISION", "REAL", "DATE", "TIMESTAMP", "TIMESTAMPTZ", "JSONB", "JSON", "UUID", "BYTEA"}
	case "mysql":
		return []string{"BIGINT", "INT", "SMALLINT", "TINYINT", "BOOLEAN", "TEXT", "VARCHAR", "CHAR", "DECIMAL", "DOUBLE", "FLOAT", "DATE", "DATETIME", "TIMESTAMP", "JSON", "BLOB"}
	case "sqlserver":
		return []string{"BIGINT", "INT", "SMALLINT", "TINYINT", "BIT", "NVARCHAR", "VARCHAR", "NCHAR", "CHAR", "DECIMAL", "FLOAT", "REAL", "DATE", "DATETIME2", "TIME", "UNIQUEIDENTIFIER", "VARBINARY"}
	case "oracle":
		return []string{"NUMBER", "BINARY_DOUBLE", "BINARY_FLOAT", "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR", "CLOB", "NCLOB", "BLOB", "RAW", "DATE", "TIMESTAMP"}
	default:
		return []string{"INTEGER", "REAL", "TEXT", "BLOB", "NUMERIC", "BOOLEAN", "DATE", "DATETIME", "JSON"}
	}
}

func invalid(format string, args ...any) error {
	return model.NewError("invalid_ddl", fmt.Sprintf(format, args...), "", false)
}

func cleanIdent(kind, name string) (string, error) {
	name = strings.TrimSpace(name)
	if !identRe.MatchString(name) {
		return "", invalid("%s name is required and must be at most 128 characters", kind)
	}
	return name, nil
}

func normalizeType(dialect, raw string) (string, error) {
	typ := strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(raw))), " ")
	// Friendly aliases from the UI/import inference.
	aliases := map[string]map[string]string{
		"sqlite":    {"INT": "INTEGER", "BIGINT": "INTEGER", "SMALLINT": "INTEGER", "VARCHAR": "TEXT", "CHAR": "TEXT", "DOUBLE": "REAL", "FLOAT": "REAL", "DECIMAL": "NUMERIC", "TIMESTAMP": "DATETIME", "JSONB": "JSON", "UUID": "TEXT"},
		"mysql":     {"INTEGER": "INT", "NUMERIC": "DECIMAL", "DOUBLE PRECISION": "DOUBLE", "JSONB": "JSON", "UUID": "CHAR", "BYTEA": "BLOB", "TIMESTAMPTZ": "TIMESTAMP"},
		"postgres":  {"INT": "INTEGER", "DECIMAL": "NUMERIC", "DATETIME": "TIMESTAMP", "BLOB": "BYTEA", "TINYINT": "SMALLINT"},
		"sqlserver": {"INTEGER": "INT", "BOOLEAN": "BIT", "TEXT": "NVARCHAR", "DOUBLE": "FLOAT", "DOUBLE PRECISION": "FLOAT", "NUMERIC": "DECIMAL", "DATETIME": "DATETIME2", "TIMESTAMP": "DATETIME2", "JSON": "NVARCHAR", "UUID": "UNIQUEIDENTIFIER", "BLOB": "VARBINARY"},
		"oracle":    {"INTEGER": "NUMBER", "BIGINT": "NUMBER", "INT": "NUMBER", "SMALLINT": "NUMBER", "BOOLEAN": "NUMBER", "TEXT": "CLOB", "VARCHAR": "VARCHAR2", "DOUBLE": "BINARY_DOUBLE", "DOUBLE PRECISION": "BINARY_DOUBLE", "FLOAT": "BINARY_FLOAT", "REAL": "BINARY_FLOAT", "DECIMAL": "NUMBER", "NUMERIC": "NUMBER", "DATETIME": "TIMESTAMP", "JSON": "CLOB", "JSONB": "CLOB", "UUID": "VARCHAR2", "BYTEA": "BLOB"},
	}
	if alias, ok := aliases[dialect][typ]; ok {
		typ = alias
	}
	for _, allowed := range Types(dialect) {
		if typ == allowed {
			return typ, nil
		}
	}
	return "", invalid("Unsupported %s column type: %s", dialect, raw)
}

func typeSQL(dialect string, col model.DesignerColumn, typ string) (string, error) {
	if col.Length < 0 || col.Length > 65535 || col.Precision < 0 || col.Precision > 65 || col.Scale < 0 || col.Scale > 30 {
		return "", invalid("Length/precision/scale for column %s is out of range", col.Name)
	}
	switch typ {
	case "VARCHAR", "CHAR", "NVARCHAR", "NCHAR", "VARBINARY", "VARCHAR2", "NVARCHAR2", "RAW":
		length := col.Length
		if length == 0 {
			length = 255
			if typ == "CHAR" && dialect == "mysql" {
				length = 36 // UUID-friendly default; UI can override
			}
		}
		return fmt.Sprintf("%s(%d)", typ, length), nil
	case "NUMERIC", "DECIMAL", "NUMBER":
		if col.Precision > 0 {
			if col.Scale > col.Precision && dialect != "sqlite" {
				return "", invalid("Scale cannot exceed precision for column %s", col.Name)
			}
			return fmt.Sprintf("%s(%d,%d)", typ, col.Precision, col.Scale), nil
		}
	}
	return typ, nil
}

func defaultSQL(dialect string, col model.DesignerColumn) (string, error) {
	if !col.HasDefault {
		return "", nil
	}
	v := strings.TrimSpace(col.DefaultValue)
	upper := strings.ToUpper(v)
	switch upper {
	case "NULL", "CURRENT_TIMESTAMP", "CURRENT_DATE", "CURRENT_TIME":
		if dialect == "oracle" {
			// Oracle has no CURRENT_TIME; SYSTIMESTAMP/SYSDATE
			// are the spellings that exist on every version.
			switch upper {
			case "CURRENT_TIMESTAMP", "CURRENT_TIME":
				return " DEFAULT SYSTIMESTAMP", nil
			case "CURRENT_DATE":
				return " DEFAULT SYSDATE", nil
			}
		}
		if dialect == "sqlserver" && upper == "CURRENT_DATE" {
			return " DEFAULT (CAST(GETDATE() AS DATE))", nil
		}
		if dialect == "sqlserver" && upper == "CURRENT_TIME" {
			return " DEFAULT (CAST(GETDATE() AS TIME))", nil
		}
		return " DEFAULT " + upper, nil
	case "TRUE", "FALSE":
		if dialect == "sqlite" || dialect == "sqlserver" || dialect == "oracle" {
			if upper == "TRUE" {
				return " DEFAULT 1", nil
			}
			return " DEFAULT 0", nil
		}
		return " DEFAULT " + upper, nil
	}
	if v == "" {
		return " DEFAULT ''", nil
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil && regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`).MatchString(v) {
		return " DEFAULT " + v, nil
	}
	// Literal string. Backslashes are doubled for MySQL string syntax.
	if dialect == "mysql" {
		v = strings.ReplaceAll(v, `\`, `\\`)
	}
	return " DEFAULT '" + strings.ReplaceAll(v, "'", "''") + "'", nil
}

func fkAction(raw string) (string, error) {
	action := strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(raw))), " ")
	switch action {
	case "", "NO ACTION", "RESTRICT", "CASCADE", "SET NULL", "SET DEFAULT":
		return action, nil
	default:
		return "", invalid("Unsupported foreign-key action: %s", raw)
	}
}

func referencesSQL(d drivers.Dialect, refTable, refColumn, onDelete, onUpdate string) (string, error) {
	refTable, err := cleanIdent("Referenced table", refTable)
	if err != nil {
		return "", err
	}
	refColumn, err = cleanIdent("Referenced column", refColumn)
	if err != nil {
		return "", err
	}
	del, err := fkAction(onDelete)
	if err != nil {
		return "", err
	}
	upd, err := fkAction(onUpdate)
	if err != nil {
		return "", err
	}
	out := " REFERENCES " + d.QuoteIdent(refTable) + " (" + d.QuoteIdent(refColumn) + ")"
	if d.Name() == "oracle" {
		// Oracle FKs have no ON UPDATE action and no SET DEFAULT;
		// refuse rather than silently dropping the request.
		if upd != "" && upd != "NO ACTION" {
			return "", invalid("Oracle foreign keys do not support ON UPDATE %s", upd)
		}
		if del == "SET DEFAULT" {
			return "", invalid("Oracle foreign keys do not support ON DELETE SET DEFAULT")
		}
		if del == "RESTRICT" {
			del = "NO ACTION"
		}
		upd = ""
	}
	// T-SQL has no RESTRICT; NO ACTION is the equivalent.
	if d.Name() == "sqlserver" {
		if del == "RESTRICT" {
			del = "NO ACTION"
		}
		if upd == "RESTRICT" {
			upd = "NO ACTION"
		}
	}
	if del != "" && del != "NO ACTION" {
		out += " ON DELETE " + del
	}
	if upd != "" && upd != "NO ACTION" {
		out += " ON UPDATE " + upd
	}
	return out, nil
}

func columnSQL(d drivers.Dialect, col model.DesignerColumn, singlePK bool) (string, error) {
	name, err := cleanIdent("Column", col.Name)
	if err != nil {
		return "", err
	}
	typ, err := normalizeType(d.Name(), col.Type)
	if err != nil {
		return "", err
	}
	typeText, err := typeSQL(d.Name(), col, typ)
	if err != nil {
		return "", err
	}
	// Auto-increment representations.
	if col.AutoIncrement {
		if !col.PrimaryKey {
			return "", invalid("Auto-increment column %s must be the primary key", name)
		}
		switch d.Name() {
		case "sqlite":
			if typ != "INTEGER" {
				return "", invalid("SQLite auto-increment requires INTEGER PRIMARY KEY")
			}
			typeText = "INTEGER"
		case "postgres":
			// Identity is the modern, explicit form.
			typeText += " GENERATED BY DEFAULT AS IDENTITY"
		case "mysql":
			typeText += " AUTO_INCREMENT"
		case "sqlserver":
			typeText += " IDENTITY(1,1)"
		case "oracle":
			typeText += " GENERATED BY DEFAULT AS IDENTITY"
		}
	}
	out := d.QuoteIdent(name) + " " + typeText
	if col.PrimaryKey && singlePK {
		out += " PRIMARY KEY"
		if d.Name() == "sqlite" && col.AutoIncrement {
			out += " AUTOINCREMENT"
		}
	}
	def, err := defaultSQL(d.Name(), col)
	if err != nil {
		return "", err
	}
	if d.Name() == "oracle" {
		// Oracle column order is datatype [DEFAULT expr]
		// [constraints]; NOT NULL before DEFAULT is ORA-03076.
		out += def
	}
	if !col.Nullable || col.PrimaryKey {
		// SQLite INTEGER PRIMARY KEY is implicitly NOT NULL in practice;
		// spelling it out is harmless and clearer.
		out += " NOT NULL"
	}
	if d.Name() != "oracle" {
		out += def
	}
	if col.Unique && !col.PrimaryKey {
		out += " UNIQUE"
	}
	if strings.TrimSpace(col.RefTable) != "" {
		ref, err := referencesSQL(d, col.RefTable, col.RefColumn, col.OnDelete, col.OnUpdate)
		if err != nil {
			return "", err
		}
		out += ref
	} else if strings.TrimSpace(col.RefColumn) != "" {
		return "", invalid("Column %s has a referenced column but no referenced table", name)
	}
	return out, nil
}

func quotedList(d drivers.Dialect, names []string, kind string) (string, []string, error) {
	if len(names) == 0 {
		return "", nil, invalid("At least one %s column is required", kind)
	}
	clean := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		n, err := cleanIdent(kind+" column", name)
		if err != nil {
			return "", nil, err
		}
		key := strings.ToLower(n)
		if seen[key] {
			return "", nil, invalid("Duplicate %s column: %s", kind, n)
		}
		seen[key] = true
		clean = append(clean, n)
	}
	quoted := make([]string, len(clean))
	for i, n := range clean {
		quoted[i] = d.QuoteIdent(n)
	}
	return strings.Join(quoted, ", "), clean, nil
}

func defaultIndexName(table string, columns []string, unique bool) string {
	prefix := "idx"
	if unique {
		prefix = "uq"
	}
	name := prefix + "_" + table + "_" + strings.Join(columns, "_")
	name = regexp.MustCompile(`[^A-Za-z0-9_]+`).ReplaceAllString(name, "_")
	if len(name) > 60 {
		name = name[:60]
	}
	return strings.Trim(name, "_")
}

// Preview validates req and generates DDL without executing it.
// existing may be nil for create_table; app layer supplies it for alters
// so unknown tables/columns/indexes are rejected before preview.
func Preview(d drivers.Dialect, req model.DDLRequest, existing *model.TableDetail) (model.DDLPreview, error) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	table, err := cleanIdent("Table", req.Table)
	if err != nil {
		return model.DDLPreview{}, err
	}
	preview := model.DDLPreview{
		Statements: []string{}, Warnings: []string{}, Table: table,
		Transactional: d.Name() != "mysql" && d.Name() != "oracle",
	}
	if d.Name() == "oracle" {
		preview.Warnings = append(preview.Warnings,
			"Oracle DDL implicitly commits — if a later statement fails, earlier DDL in this operation may remain applied.")
	}
	if d.Name() == "mysql" {
		preview.Warnings = append(preview.Warnings,
			"MySQL DDL implicitly commits — if a later statement fails, earlier DDL in this operation may remain applied.")
	}
	columnExists := func(name string) bool {
		if existing == nil {
			return true
		}
		for _, c := range existing.Columns {
			if strings.EqualFold(c.Name, name) {
				return true
			}
		}
		return false
	}
	requireExisting := func() error {
		if existing == nil {
			return invalid("Table does not exist: %s", table)
		}
		if existing.Table.Type == "view" {
			return invalid("%s is a view — table designer operations need a base table", table)
		}
		return nil
	}

	switch action {
	case "create_table":
		if existing != nil {
			return preview, invalid("Table already exists: %s", table)
		}
		if len(req.Columns) == 0 {
			return preview, invalid("Create table needs at least one column")
		}
		seen := map[string]bool{}
		pkCount := 0
		for _, col := range req.Columns {
			name, err := cleanIdent("Column", col.Name)
			if err != nil {
				return preview, err
			}
			if seen[strings.ToLower(name)] {
				return preview, invalid("Duplicate column: %s", name)
			}
			seen[strings.ToLower(name)] = true
			if col.PrimaryKey {
				pkCount++
			}
			if col.AutoIncrement && len(req.Columns) > 0 && pkCount > 1 {
				return preview, invalid("Auto-increment cannot be part of a composite primary key")
			}
		}
		defs := make([]string, 0, len(req.Columns)+1)
		var pkNames []string
		for _, col := range req.Columns {
			def, err := columnSQL(d, col, pkCount == 1)
			if err != nil {
				return preview, err
			}
			defs = append(defs, "    "+def)
			if col.PrimaryKey {
				pkNames = append(pkNames, col.Name)
			}
		}
		if pkCount > 1 {
			list, _, err := quotedList(d, pkNames, "primary-key")
			if err != nil {
				return preview, err
			}
			defs = append(defs, "    PRIMARY KEY ("+list+")")
		}
		preview.Statements = append(preview.Statements,
			"CREATE TABLE "+d.QuoteIdent(table)+" (\n"+strings.Join(defs, ",\n")+"\n);")
	case "add_column":
		if err := requireExisting(); err != nil {
			return preview, err
		}
		name, err := cleanIdent("Column", req.Column.Name)
		if err != nil {
			return preview, err
		}
		if columnExists(name) {
			return preview, invalid("Column already exists: %s", name)
		}
		if req.Column.PrimaryKey || req.Column.AutoIncrement {
			return preview, invalid("Adding a primary-key/auto-increment column to an existing table is not supported — create a new table and migrate data")
		}
		if !req.Column.Nullable && !req.Column.HasDefault {
			preview.Warnings = append(preview.Warnings,
				"Adding a NOT NULL column without a default will fail if the table already has rows.")
		}
		col := req.Column
		// PostgreSQL/MySQL: add the column, then a named FK constraint.
		// SQLite accepts REFERENCES inline in ADD COLUMN.
		hasFK := strings.TrimSpace(col.RefTable) != ""
		if hasFK && d.Name() != "sqlite" {
			refTable, refColumn, onDelete, onUpdate := col.RefTable, col.RefColumn, col.OnDelete, col.OnUpdate
			col.RefTable, col.RefColumn = "", ""
			def, err := columnSQL(d, col, false)
			if err != nil {
				return preview, err
			}
			preview.Statements = append(preview.Statements,
				"ALTER TABLE "+d.QuoteIdent(table)+addColumnKeyword(d)+def+";")
			fk := model.DesignerForeignKey{Column: name, RefTable: refTable, RefColumn: refColumn, OnDelete: onDelete, OnUpdate: onUpdate}
			stmt, err := addFKStatement(d, table, fk)
			if err != nil {
				return preview, err
			}
			preview.Statements = append(preview.Statements, stmt)
		} else {
			def, err := columnSQL(d, col, false)
			if err != nil {
				return preview, err
			}
			preview.Statements = append(preview.Statements,
				"ALTER TABLE "+d.QuoteIdent(table)+addColumnKeyword(d)+def+";")
		}
	case "drop_column":
		if err := requireExisting(); err != nil {
			return preview, err
		}
		name, err := cleanIdent("Column", req.Column.Name)
		if err != nil {
			return preview, err
		}
		if !columnExists(name) {
			return preview, invalid("Column does not exist: %s", name)
		}
		preview.Destructive = true
		preview.ConfirmText = name
		preview.Warnings = append(preview.Warnings,
			"Dropping column "+name+" permanently deletes its data. Indexes, keys or foreign keys using it may make the database reject this operation.")
		preview.Statements = append(preview.Statements,
			"ALTER TABLE "+d.QuoteIdent(table)+" DROP COLUMN "+d.QuoteIdent(name)+";")
	case "rename_column":
		if err := requireExisting(); err != nil {
			return preview, err
		}
		oldName, err := cleanIdent("Column", req.Column.Name)
		if err != nil {
			return preview, err
		}
		newName, err := cleanIdent("New column", req.NewName)
		if err != nil {
			return preview, err
		}
		if !columnExists(oldName) {
			return preview, invalid("Column does not exist: %s", oldName)
		}
		if columnExists(newName) && !strings.EqualFold(oldName, newName) {
			return preview, invalid("Column already exists: %s", newName)
		}
		preview.Table = table
		if d.Name() == "sqlserver" {
			preview.Statements = append(preview.Statements,
				"EXEC sp_rename '"+strings.ReplaceAll(table+"."+oldName, "'", "''")+
					"', '"+strings.ReplaceAll(newName, "'", "''")+"', 'COLUMN';")
		} else {
			preview.Statements = append(preview.Statements,
				"ALTER TABLE "+d.QuoteIdent(table)+" RENAME COLUMN "+d.QuoteIdent(oldName)+" TO "+d.QuoteIdent(newName)+";")
		}
	case "rename_table":
		if err := requireExisting(); err != nil {
			return preview, err
		}
		newName, err := cleanIdent("New table", req.NewName)
		if err != nil {
			return preview, err
		}
		preview.Table = newName
		if d.Name() == "mysql" {
			preview.Statements = append(preview.Statements,
				"RENAME TABLE "+d.QuoteIdent(table)+" TO "+d.QuoteIdent(newName)+";")
		} else if d.Name() == "sqlserver" {
			preview.Statements = append(preview.Statements,
				"EXEC sp_rename '"+strings.ReplaceAll(table, "'", "''")+
					"', '"+strings.ReplaceAll(newName, "'", "''")+"';")
		} else {
			preview.Statements = append(preview.Statements,
				"ALTER TABLE "+d.QuoteIdent(table)+" RENAME TO "+d.QuoteIdent(newName)+";")
		}
	case "add_index":
		if err := requireExisting(); err != nil {
			return preview, err
		}
		list, clean, err := quotedList(d, req.IndexColumns, "index")
		if err != nil {
			return preview, err
		}
		for _, col := range clean {
			if !columnExists(col) {
				return preview, invalid("Index column does not exist: %s", col)
			}
		}
		indexName := strings.TrimSpace(req.IndexName)
		if indexName == "" {
			indexName = defaultIndexName(table, clean, req.Unique)
		}
		indexName, err = cleanIdent("Index", indexName)
		if err != nil {
			return preview, err
		}
		unique := ""
		if req.Unique {
			unique = "UNIQUE "
			preview.Warnings = append(preview.Warnings,
				"Creating a unique index will fail if existing rows contain duplicate values.")
		}
		preview.Statements = append(preview.Statements,
			"CREATE "+unique+"INDEX "+d.QuoteIdent(indexName)+" ON "+d.QuoteIdent(table)+" ("+list+");")
	case "drop_index":
		if err := requireExisting(); err != nil {
			return preview, err
		}
		indexName, err := cleanIdent("Index", req.IndexName)
		if err != nil {
			return preview, err
		}
		if existing != nil {
			found := false
			for _, ix := range existing.Indexes {
				if strings.EqualFold(ix.Name, indexName) {
					found = true
					break
				}
			}
			if !found {
				return preview, invalid("Index does not exist on %s: %s", table, indexName)
			}
		}
		preview.Destructive = true
		preview.ConfirmText = indexName
		preview.Warnings = append(preview.Warnings,
			"Dropping an index does not delete table data, but queries using it may become slower.")
		if d.Name() == "mysql" || d.Name() == "sqlserver" {
			preview.Statements = append(preview.Statements,
				"DROP INDEX "+d.QuoteIdent(indexName)+" ON "+d.QuoteIdent(table)+";")
		} else {
			preview.Statements = append(preview.Statements,
				"DROP INDEX "+d.QuoteIdent(indexName)+";")
		}
	case "add_foreign_key":
		if err := requireExisting(); err != nil {
			return preview, err
		}
		if d.Name() == "sqlite" {
			return preview, invalid("SQLite cannot add a foreign key to an existing table without rebuilding it — add the FK when creating the table, or rebuild/migrate the table manually")
		}
		if !columnExists(req.ForeignKey.Column) {
			return preview, invalid("Foreign-key column does not exist: %s", req.ForeignKey.Column)
		}
		stmt, err := addFKStatement(d, table, req.ForeignKey)
		if err != nil {
			return preview, err
		}
		preview.Warnings = append(preview.Warnings,
			"Adding a foreign key validates existing rows and will fail if orphan references exist.")
		preview.Statements = append(preview.Statements, stmt)
	case "drop_table":
		// Studio Phase 4: the schema designer stages table drops in its
		// draft model; the drop itself goes through this same structured
		// path (destructive + typed confirm + audit at the app layer).
		if err := requireExisting(); err != nil {
			return preview, err
		}
		preview.Destructive = true
		preview.ConfirmText = table
		preview.Warnings = append(preview.Warnings,
			"Dropping table "+table+" permanently deletes the table and all its rows. Foreign keys in other tables referencing it may make the database reject this operation.")
		preview.Statements = append(preview.Statements,
			"DROP TABLE "+d.QuoteIdent(table)+";")
	default:
		return preview, invalid("Unknown designer action: %s", req.Action)
	}
	return preview, nil
}

// addColumnKeyword: T-SQL spells it ALTER TABLE t ADD col ...,
// everyone else ADD COLUMN.
func addColumnKeyword(d drivers.Dialect) string {
	if d.Name() == "sqlserver" || d.Name() == "oracle" {
		return " ADD "
	}
	return " ADD COLUMN "
}

func addFKStatement(d drivers.Dialect, table string, fk model.DesignerForeignKey) (string, error) {
	column, err := cleanIdent("Foreign-key column", fk.Column)
	if err != nil {
		return "", err
	}
	ref, err := referencesSQL(d, fk.RefTable, fk.RefColumn, fk.OnDelete, fk.OnUpdate)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(fk.Name)
	if name == "" {
		name = defaultIndexName(table, []string{column}, false)
		name = "fk" + strings.TrimPrefix(name, "idx")
	}
	name, err = cleanIdent("Constraint", name)
	if err != nil {
		return "", err
	}
	return "ALTER TABLE " + d.QuoteIdent(table) +
		" ADD CONSTRAINT " + d.QuoteIdent(name) +
		" FOREIGN KEY (" + d.QuoteIdent(column) + ")" + ref + ";", nil
}

// Apply regenerates the preview (so confirm text and statements cannot
// be forged by the frontend), checks destructive confirmation and
// read-only, then executes.
func Apply(ctx context.Context, db *sql.DB, d drivers.Dialect,
	req model.DDLRequest, existing *model.TableDetail, readOnly bool) (model.DDLPreview, model.DDLResult, error) {
	preview, err := Preview(d, req, existing)
	if err != nil {
		return preview, model.DDLResult{}, err
	}
	if readOnly {
		return preview, model.DDLResult{}, model.NewError("read_only",
			"This connection is read-only — table designer changes are disabled", "", false)
	}
	if preview.ConfirmText != "" && strings.TrimSpace(req.ConfirmText) != preview.ConfirmText {
		return preview, model.DDLResult{}, model.NewError("confirm_required",
			"Type "+preview.ConfirmText+" to confirm this destructive change", "", false)
	}
	start := time.Now()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return preview, model.DDLResult{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	for _, stmt := range preview.Statements {
		if _, err := tx.ExecContext(ctx, strings.TrimSuffix(stmt, ";")); err != nil {
			return preview, model.DDLResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return preview, model.DDLResult{}, err
	}
	committed = true
	return preview, model.DDLResult{
		Table: preview.Table, Statements: len(preview.Statements),
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}
