package drivers

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, no CGO
)

// SQLite implements Dialect for SQLite files.
type SQLite struct{}

func (SQLite) Name() string { return "sqlite" }

// Open opens the SQLite file. Read-only profiles use the mode=ro URI so
// the database file itself refuses writes (layer 3 of the read-only
// guard), even if a bug let a mutation through the upper layers.
func (SQLite) Open(p model.Profile, _ string) (*sql.DB, error) {
	if strings.TrimSpace(p.Path) == "" {
		return nil, model.NewError("invalid_profile", "SQLite file path is empty", "", false)
	}
	dsn := "file:" + p.Path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	if p.ReadOnly {
		dsn = "file:" + p.Path + "?mode=ro&_pragma=busy_timeout(5000)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite allows one writer; a single connection also keeps
	// session-level PRAGMAs (query_only) effective.
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

// QuoteIdent double-quotes an identifier, escaping embedded quotes.
// Callers must still whitelist identifiers against the schema first.
func (SQLite) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (SQLite) Placeholder(int) string { return "?" }

func (d SQLite) ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name, type, COALESCE(sql, '')
		FROM sqlite_master
		WHERE type IN ('table', 'view') AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY type, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []model.TableInfo
	for rows.Next() {
		var t model.TableInfo
		if err := rows.Scan(&t.Name, &t.Type, &t.SQL); err != nil {
			return nil, err
		}
		t.RowEstimate = -1
		tables = append(tables, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Best-effort row estimates from dbstat (no exact COUNT while listing).
	// dbstat may not be compiled in; failure just leaves estimates unknown.
	estimates := map[string]int64{}
	if erows, err := db.QueryContext(ctx,
		`SELECT name, SUM(ncell) FROM dbstat GROUP BY name`); err == nil {
		defer erows.Close()
		for erows.Next() {
			var name string
			var n sql.NullInt64
			if err := erows.Scan(&name, &n); err == nil && n.Valid {
				estimates[name] = n.Int64
			}
		}
	}
	for i := range tables {
		if n, ok := estimates[tables[i].Name]; ok {
			tables[i].RowEstimate = n
		}
	}
	if tables == nil {
		tables = []model.TableInfo{}
	}
	return tables, nil
}

func (d SQLite) ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT name, type, "notnull", dflt_value, pk FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := []model.ColumnInfo{}
	for rows.Next() {
		var c model.ColumnInfo
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		c.NotNull = notNull != 0
		c.PK = pk > 0
		c.PKPosition = pk
		if dflt.Valid {
			c.HasDefault = true
			c.DefaultValue = dflt.String
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d SQLite) ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT name, "unique" FROM pragma_index_list(?)`, table)
	if err != nil {
		return nil, err
	}
	var indexes []model.IndexInfo
	for rows.Next() {
		var ix model.IndexInfo
		var unique int
		if err := rows.Scan(&ix.Name, &unique); err != nil {
			rows.Close()
			return nil, err
		}
		ix.Unique = unique != 0
		ix.Columns = []string{}
		indexes = append(indexes, ix)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range indexes {
		crows, err := db.QueryContext(ctx,
			`SELECT name FROM pragma_index_info(?) ORDER BY seqno`, indexes[i].Name)
		if err != nil {
			return nil, err
		}
		for crows.Next() {
			var name sql.NullString
			if err := crows.Scan(&name); err != nil {
				crows.Close()
				return nil, err
			}
			if name.Valid {
				indexes[i].Columns = append(indexes[i].Columns, name.String)
			}
		}
		crows.Close()
	}
	if indexes == nil {
		indexes = []model.IndexInfo{}
	}
	return indexes, nil
}

func (d SQLite) ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, "table", "from", COALESCE("to", ''), on_update, on_delete
		FROM pragma_foreign_key_list(?) ORDER BY id, seq`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fks := []model.FKInfo{}
	for rows.Next() {
		var fk model.FKInfo
		if err := rows.Scan(&fk.ID, &fk.ToTable, &fk.FromColumn, &fk.ToColumn, &fk.OnUpdate, &fk.OnDelete); err != nil {
			return nil, err
		}
		fks = append(fks, fk)
	}
	return fks, rows.Err()
}

// ApplyReadOnly sets PRAGMA query_only on the (single) connection. For
// read-only profiles Open already used mode=ro; this is belt-and-braces
// and also covers a session switched to read-only after opening.
func (SQLite) ApplyReadOnly(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `PRAGMA query_only = ON`)
	if err != nil {
		return fmt.Errorf("apply read-only: %w", err)
	}
	return nil
}

func (SQLite) Classify(sqlText string) StmtKind { return Classify(sqlText) }

func (d SQLite) SearchExpr(c model.ColumnInfo, placeholder string) string {
	return d.QuoteIdent(c.Name) + " LIKE " + placeholder + ` ESCAPE '\'`
}

func (SQLite) ServerVersion(ctx context.Context, db *sql.DB) (string, error) {
	var v string
	err := db.QueryRowContext(ctx, `SELECT sqlite_version()`).Scan(&v)
	return v, err
}

// ListIncomingForeignKeys scans every table's pragma_foreign_key_list for
// references to table (SQLite has no reverse-FK catalog). Callers cache
// the result in the schema service. A NULL "to" column means the FK
// references the parent primary key implicitly; it is resolved to the PK
// column at the same position so callers always get a concrete ToColumn.
func (d SQLite) ListIncomingForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.IncomingFK, error) {
	// Resolve implicit PK references against the target's PK columns.
	targetCols, err := d.ListColumns(ctx, db, table)
	if err != nil {
		return nil, err
	}
	var pkCols []model.ColumnInfo
	for _, c := range targetCols {
		if c.PK {
			pkCols = append(pkCols, c)
		}
	}
	// PKPosition order (stable for the common single-column PK).
	for i := 1; i < len(pkCols); i++ {
		for j := i; j > 0 && pkCols[j].PKPosition < pkCols[j-1].PKPosition; j-- {
			pkCols[j], pkCols[j-1] = pkCols[j-1], pkCols[j]
		}
	}

	rows, err := db.QueryContext(ctx, `
		SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var children []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		children = append(children, name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	incoming := []model.IncomingFK{}
	for _, child := range children {
		fkRows, err := db.QueryContext(ctx, `
			SELECT seq, "table", "from", "to", on_update, on_delete
			FROM pragma_foreign_key_list(?) ORDER BY id, seq`, child)
		if err != nil {
			return nil, err
		}
		for fkRows.Next() {
			var seq int
			var toTable, fromCol, onUpdate, onDelete string
			var toCol sql.NullString
			if err := fkRows.Scan(&seq, &toTable, &fromCol, &toCol, &onUpdate, &onDelete); err != nil {
				fkRows.Close()
				return nil, err
			}
			if toTable != table {
				continue
			}
			to := toCol.String
			if !toCol.Valid || to == "" {
				if seq < len(pkCols) {
					to = pkCols[seq].Name
				} else {
					continue // cannot name the referenced column
				}
			}
			incoming = append(incoming, model.IncomingFK{
				FromTable: child, FromColumn: fromCol, ToColumn: to,
				OnUpdate: onUpdate, OnDelete: onDelete,
			})
		}
		if err := fkRows.Err(); err != nil {
			fkRows.Close()
			return nil, err
		}
		fkRows.Close()
	}
	return incoming, nil
}
