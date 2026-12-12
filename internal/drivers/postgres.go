package drivers

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
)

// Postgres implements Dialect for PostgreSQL. Schema scopes all
// introspection (default "public").
type Postgres struct {
	Schema string
}

func (Postgres) Name() string { return "postgres" }

func (d Postgres) schema() string {
	if strings.TrimSpace(d.Schema) == "" {
		return "public"
	}
	return d.Schema
}

// BuildPostgresDSN builds a pgx URL DSN for a profile. Exported for
// tests. Userinfo and path are URL-escaped so passwords containing
// @ : / ? # etc. survive round-tripping through pgx's parser.
func BuildPostgresDSN(p model.Profile, secret string) (string, error) {
	host := strings.TrimSpace(p.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := p.Port
	if port <= 0 {
		port = 5432
	}
	schema := strings.TrimSpace(p.Schema)
	if schema == "" {
		schema = "public"
	}
	connectTimeout := p.ConnectTimeoutSec
	if connectTimeout <= 0 {
		connectTimeout = 5
	}

	// TLS over an SSH tunnel: Host is rewritten to 127.0.0.1 by the
	// app layer. sslmode=require encrypts without hostname
	// verification and verify-ca checks the chain only, so neither
	// breaks on the loopback name (unlike verify-full, which this app
	// does not use). TLSServerName is therefore MySQL-only.
	q := url.Values{}
	switch strings.ToLower(strings.TrimSpace(p.TLSMode)) {
	case "", "preferred":
		q.Set("sslmode", "prefer")
	case "disable":
		q.Set("sslmode", "disable")
	case "required":
		if strings.TrimSpace(p.TLSCAPath) != "" {
			// verify-ca checks the chain against the given CA bundle.
			q.Set("sslmode", "verify-ca")
			q.Set("sslrootcert", p.TLSCAPath)
		} else {
			q.Set("sslmode", "require")
		}
	default:
		return "", model.NewError("invalid_profile",
			"Unknown TLS mode: "+p.TLSMode+" (use disable, preferred or required)", "", false)
	}
	q.Set("connect_timeout", strconv.Itoa(connectTimeout))
	q.Set("application_name", "db-quick-browser")
	// Runtime params pgx sends in the startup packet. search_path puts
	// the profile schema first so unqualified table names in grid queries
	// resolve there; default_transaction_read_only is layer 3 of the
	// read-only guard (every pooled session starts read-only).
	q.Set("search_path", schema+",public")
	if p.ReadOnly {
		q.Set("default_transaction_read_only", "on")
	}

	u := &url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(host, strconv.Itoa(port)),
		Path:     "/" + p.Database,
		RawQuery: q.Encode(),
	}
	if p.Username != "" {
		if secret != "" {
			u.User = url.UserPassword(p.Username, secret)
		} else {
			u.User = url.User(p.Username)
		}
	}
	return u.String(), nil
}

// Open builds the pool (5 connections, per SPEC).
func (d Postgres) Open(p model.Profile, secret string) (*sql.DB, error) {
	if strings.TrimSpace(p.Schema) == "" {
		p.Schema = d.schema()
	}
	dsn, err := BuildPostgresDSN(p, secret)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

// QuoteIdent double-quotes an identifier, escaping embedded quotes.
func (Postgres) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (Postgres) Placeholder(n int) string { return "$" + strconv.Itoa(n) }

func (d Postgres) SearchExpr(c model.ColumnInfo, placeholder string) string {
	// json/jsonb/uuid have no ILIKE operator; cast to text first.
	t := strings.ToLower(c.Type)
	expr := d.QuoteIdent(c.Name)
	if strings.Contains(t, "json") || strings.Contains(t, "uuid") {
		expr += "::text"
	}
	return expr + " ILIKE " + placeholder + ` ESCAPE '\'`
}

func (d Postgres) ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.relname, c.relkind, c.reltuples
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'v', 'm')
		ORDER BY c.relkind, c.relname`, d.schema())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := []model.TableInfo{}
	for rows.Next() {
		var name string
		var relkind, reltuples any
		if err := rows.Scan(&name, &relkind, &reltuples); err != nil {
			return nil, err
		}
		t := model.TableInfo{Name: name, Type: "table", RowEstimate: -1}
		if kind := charValue(relkind); kind == 'v' || kind == 'm' {
			t.Type = "view"
		} else if estimate, ok := floatValue(reltuples); ok && estimate >= 0 {
			t.RowEstimate = int64(estimate)
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func (d Postgres) ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT a.attname,
			format_type(a.atttypid, a.atttypmod),
			a.attnotnull,
			pg_get_expr(ad.adbin, ad.adrelid),
			COALESCE(pk.pos, 0)
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
		LEFT JOIN LATERAL (
			SELECT k.ord AS pos
			FROM pg_index i
			CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
			WHERE i.indrelid = a.attrelid AND i.indisprimary AND k.attnum = a.attnum
		) pk ON true
		WHERE n.nspname = $1 AND c.relname = $2
			AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := []model.ColumnInfo{}
	for rows.Next() {
		var c model.ColumnInfo
		var dflt sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &c.NotNull, &dflt, &c.PKPosition); err != nil {
			return nil, err
		}
		c.PK = c.PKPosition > 0
		if dflt.Valid {
			c.HasDefault = true
			c.DefaultValue = dflt.String
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (d Postgres) ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT ic.relname, i.indisunique, a.attname
		FROM pg_index i
		JOIN pg_class tc ON tc.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = tc.relnamespace
		JOIN pg_class ic ON ic.oid = i.indexrelid
		CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
		LEFT JOIN pg_attribute a ON a.attrelid = tc.oid AND a.attnum = k.attnum
		WHERE n.nspname = $1 AND tc.relname = $2
		ORDER BY ic.relname, k.ord`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byName := map[string]*model.IndexInfo{}
	var order []string
	for rows.Next() {
		var name string
		var unique bool
		var column sql.NullString
		if err := rows.Scan(&name, &unique, &column); err != nil {
			return nil, err
		}
		ix, ok := byName[name]
		if !ok {
			ix = &model.IndexInfo{Name: name, Unique: unique, Columns: []string{}}
			byName[name] = ix
			order = append(order, name)
		}
		// Expression indexes have attnum 0 -> NULL attname; skip those
		// entries rather than inventing a column name.
		if column.Valid {
			ix.Columns = append(ix.Columns, column.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	indexes := []model.IndexInfo{}
	for _, name := range order {
		indexes = append(indexes, *byName[name])
	}
	return indexes, nil
}

func (d Postgres) ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT con.conname, fa.attname, rc.relname, ra.attname,
			con.confupdtype, con.confdeltype
		FROM pg_constraint con
		JOIN pg_class tc ON tc.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = tc.relnamespace
		JOIN pg_class rc ON rc.oid = con.confrelid
		CROSS JOIN LATERAL unnest(con.conkey, con.confkey)
			WITH ORDINALITY AS k(from_attnum, to_attnum, ord)
		JOIN pg_attribute fa ON fa.attrelid = tc.oid AND fa.attnum = k.from_attnum
		JOIN pg_attribute ra ON ra.attrelid = rc.oid AND ra.attnum = k.to_attnum
		WHERE con.contype = 'f' AND n.nspname = $1 AND tc.relname = $2
		ORDER BY con.conname, k.ord`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fks := []model.FKInfo{}
	ids := map[string]int{}
	for rows.Next() {
		var constraint string
		var fk model.FKInfo
		var onUpdate, onDelete any
		if err := rows.Scan(&constraint, &fk.FromColumn, &fk.ToTable, &fk.ToColumn,
			&onUpdate, &onDelete); err != nil {
			return nil, err
		}
		id, ok := ids[constraint]
		if !ok {
			id = len(ids)
			ids[constraint] = id
		}
		fk.ID = id
		fk.OnUpdate = fkAction(onUpdate)
		fk.OnDelete = fkAction(onDelete)
		fks = append(fks, fk)
	}
	return fks, rows.Err()
}

// charValue normalises a PostgreSQL "char" column value, which pgx may
// deliver as byte, []byte or string depending on version/path.
func charValue(v any) byte {
	switch val := v.(type) {
	case byte:
		return val
	case []byte:
		if len(val) > 0 {
			return val[0]
		}
	case string:
		if len(val) > 0 {
			return val[0]
		}
	case int64:
		return byte(val & 0xff)
	}
	return 0
}

// floatValue normalises reltuples (real/float4) to float64.
func floatValue(v any) (float64, bool) {
	switch val := v.(type) {
	case float32:
		return float64(val), true
	case float64:
		return val, true
	case int64:
		return float64(val), true
	}
	return 0, false
}

// fkAction maps pg_constraint confupdtype/confdeltype chars to SQL names.
func fkAction(code any) string {
	switch charValue(code) {
	case 'c':
		return "CASCADE"
	case 'n':
		return "SET NULL"
	case 'd':
		return "SET DEFAULT"
	case 'r':
		return "RESTRICT"
	default: // 'a'
		return "NO ACTION"
	}
}

// ApplyReadOnly sets the session default for new transactions. Open
// already passes default_transaction_read_only=on as a startup parameter
// for read-only profiles (covering every pooled connection); this covers
// a session switched to read-only after opening.
func (Postgres) ApplyReadOnly(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, "SET default_transaction_read_only = on")
	if err != nil {
		return fmt.Errorf("apply read-only: %w", err)
	}
	return nil
}

func (Postgres) Classify(sqlText string) StmtKind { return Classify(sqlText) }

func (Postgres) ServerVersion(ctx context.Context, db *sql.DB) (string, error) {
	var v string
	if err := db.QueryRowContext(ctx, "SELECT version()").Scan(&v); err != nil {
		return "", err
	}
	// "PostgreSQL 16.2 on x86_64-..." -> "PostgreSQL 16.2"
	if i := strings.Index(v, " on "); i > 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v), nil
}

// ListIncomingForeignKeys returns FKs referencing table. Both the child
// and parent tables are restricted to the profile schema: IncomingFK
// carries bare table names, and the referenced-by count query resolves
// them through the session search_path, so a cross-schema child could
// not be counted safely.
func (d Postgres) ListIncomingForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.IncomingFK, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT tc.relname, fa.attname, ra.attname,
			con.confupdtype, con.confdeltype
		FROM pg_constraint con
		JOIN pg_class tc ON tc.oid = con.conrelid
		JOIN pg_namespace tn ON tn.oid = tc.relnamespace
		JOIN pg_class rc ON rc.oid = con.confrelid
		JOIN pg_namespace rn ON rn.oid = rc.relnamespace
		CROSS JOIN LATERAL unnest(con.conkey, con.confkey)
			WITH ORDINALITY AS k(from_attnum, to_attnum, ord)
		JOIN pg_attribute fa ON fa.attrelid = tc.oid AND fa.attnum = k.from_attnum
		JOIN pg_attribute ra ON ra.attrelid = rc.oid AND ra.attnum = k.to_attnum
		WHERE con.contype = 'f' AND tn.nspname = $1 AND rn.nspname = $1
			AND rc.relname = $2
		ORDER BY tc.relname, con.conname, k.ord`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	incoming := []model.IncomingFK{}
	for rows.Next() {
		var fk model.IncomingFK
		var onUpdate, onDelete any
		if err := rows.Scan(&fk.FromTable, &fk.FromColumn, &fk.ToColumn,
			&onUpdate, &onDelete); err != nil {
			return nil, err
		}
		fk.OnUpdate = fkAction(onUpdate)
		fk.OnDelete = fkAction(onDelete)
		incoming = append(incoming, fk)
	}
	return incoming, rows.Err()
}
