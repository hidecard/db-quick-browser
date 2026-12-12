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

	_ "github.com/microsoft/go-mssqldb" // registers the "sqlserver" database/sql driver (pure Go)
)

// SQLServer implements Dialect for Microsoft SQL Server. Schema
// scopes all introspection (default "dbo"), like PostgreSQL's
// public. Identifiers are bracket-quoted, placeholders are @pN.
//
// Read-only honesty: T-SQL has no per-session read-only switch
// (there is no SET SESSION TRANSACTION READ ONLY equivalent).
// Read-only profiles therefore rely on layer 1 (UI disables
// mutations) and layer 2 (backend Classify rejects non-SELECT
// before execution); layer 3 is best-effort only —
// ApplicationIntent=ReadOnly in the DSN routes to a readable
// secondary on Availability Group listeners, and ApplyReadOnly
// pins the isolation level. Neither stops a write on a standalone
// server if the upper layers were bypassed; use a login with only
// SELECT grants for a hard guarantee.
type SQLServer struct {
	Schema string
}

func (SQLServer) Name() string { return "sqlserver" }

func (d SQLServer) schema() string {
	if strings.TrimSpace(d.Schema) == "" {
		return "dbo"
	}
	return d.Schema
}

// BuildSQLServerDSN builds a go-mssqldb URL DSN for a profile.
// Exported for tests. The password travels in URL userinfo
// (percent-escaped by net/url); callers must never log the result.
//
// TLS mapping: disable -> encrypt=disable; preferred (default) ->
// encrypt=true + TrustServerCertificate=true (encrypted but the
// self-signed certificate most SQL Servers present is not
// verified); required -> encrypt=true with certificate
// verification, against TLSCAPath when given. TLSServerName (SSH
// tunnel: host rewritten to 127.0.0.1) becomes hostNameInCertificate.
func BuildSQLServerDSN(p model.Profile, secret string) (string, error) {
	host := strings.TrimSpace(p.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := p.Port
	if port <= 0 {
		port = 1433
	}
	connectTimeout := p.ConnectTimeoutSec
	if connectTimeout <= 0 {
		connectTimeout = 5
	}
	q := url.Values{}
	if strings.TrimSpace(p.Database) != "" {
		q.Set("database", p.Database)
	}
	q.Set("connection timeout", strconv.Itoa(connectTimeout))
	q.Set("app name", "db-quick-browser")
	switch strings.ToLower(strings.TrimSpace(p.TLSMode)) {
	case "", "preferred":
		q.Set("encrypt", "true")
		q.Set("TrustServerCertificate", "true")
	case "disable":
		q.Set("encrypt", "disable")
	case "required":
		q.Set("encrypt", "true")
		q.Set("TrustServerCertificate", "false")
		if strings.TrimSpace(p.TLSCAPath) != "" {
			q.Set("certificate", p.TLSCAPath)
		}
		if strings.TrimSpace(p.TLSServerName) != "" {
			q.Set("hostNameInCertificate", strings.TrimSpace(p.TLSServerName))
		}
	default:
		return "", model.NewError("invalid_profile",
			"Unknown TLS mode: "+p.TLSMode+" (use disable, preferred or required)", "", false)
	}
	if p.ReadOnly && strings.TrimSpace(p.Database) != "" {
		// Availability Group read-only routing; harmless elsewhere.
		// Requires a database (driver restriction), hence the guard.
		q.Set("ApplicationIntent", "ReadOnly")
	}
	u := &url.URL{
		Scheme:   "sqlserver",
		Host:     net.JoinHostPort(host, strconv.Itoa(port)),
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
func (d SQLServer) Open(p model.Profile, secret string) (*sql.DB, error) {
	dsn, err := BuildSQLServerDSN(p, secret)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlserver", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

// QuoteIdent bracket-quotes an identifier, doubling embedded
// closing brackets (the T-SQL escape).
func (SQLServer) QuoteIdent(name string) string {
	return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
}

func (SQLServer) Placeholder(n int) string { return "@p" + strconv.Itoa(n) }

func (d SQLServer) SearchExpr(c model.ColumnInfo, placeholder string) string {
	// T-SQL LIKE: ESCAPE '\' makes \% \_ \[ literal (query.escapeLike
	// escapes all of them). Non-text columns never reach here.
	return d.QuoteIdent(c.Name) + " LIKE " + placeholder + ` ESCAPE '\'`
}

// PageClause implements the optional pager interface used by
// internal/query: T-SQL has no LIMIT, paging is OFFSET/FETCH and
// requires an ORDER BY.
func (SQLServer) PageClause(limitPlaceholder, offsetPlaceholder string, hasOrder bool) string {
	clause := ""
	if !hasOrder {
		clause += " ORDER BY (SELECT NULL)"
	}
	return clause + " OFFSET " + offsetPlaceholder + " ROWS FETCH NEXT " +
		limitPlaceholder + " ROWS ONLY"
}

func (d SQLServer) ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.name, 'table',
			COALESCE((SELECT SUM(p.rows) FROM sys.partitions p
				WHERE p.object_id = t.object_id AND p.index_id IN (0, 1)), -1)
		FROM sys.tables t
		JOIN sys.schemas s ON s.schema_id = t.schema_id
		WHERE s.name = @p1
		UNION ALL
		SELECT v.name, 'view', -1
		FROM sys.views v
		JOIN sys.schemas s ON s.schema_id = v.schema_id
		WHERE s.name = @p1
		ORDER BY 2, 1`, d.schema())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := []model.TableInfo{}
	for rows.Next() {
		var t model.TableInfo
		if err := rows.Scan(&t.Name, &t.Type, &t.RowEstimate); err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func (d SQLServer) ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.name, ty.name, c.max_length, c.precision, c.scale,
			c.is_nullable, dc.definition, COALESCE(pk.key_ordinal, 0)
		FROM sys.columns c
		JOIN sys.types ty ON ty.user_type_id = c.user_type_id
		LEFT JOIN sys.default_constraints dc
			ON dc.parent_object_id = c.object_id AND dc.parent_column_id = c.column_id
		LEFT JOIN (
			SELECT ic.object_id, ic.column_id, ic.key_ordinal
			FROM sys.index_columns ic
			JOIN sys.indexes i ON i.object_id = ic.object_id AND i.index_id = ic.index_id
			WHERE i.is_primary_key = 1
		) pk ON pk.object_id = c.object_id AND pk.column_id = c.column_id
		WHERE c.object_id = OBJECT_ID(QUOTENAME(@p1) + N'.' + QUOTENAME(@p2))
		ORDER BY c.column_id`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := []model.ColumnInfo{}
	for rows.Next() {
		var c model.ColumnInfo
		var typeName string
		var maxLength, precision, scale int
		var nullable bool
		var dflt sql.NullString
		if err := rows.Scan(&c.Name, &typeName, &maxLength, &precision, &scale,
			&nullable, &dflt, &c.PKPosition); err != nil {
			return nil, err
		}
		c.Type = sqlServerTypeName(typeName, maxLength, precision, scale)
		c.NotNull = !nullable
		c.PK = c.PKPosition > 0
		if dflt.Valid {
			c.HasDefault = true
			c.DefaultValue = dflt.String
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

// sqlServerTypeName renders e.g. nvarchar(100), decimal(18,2),
// varbinary(max) from sys.columns metadata. max_length is in
// bytes; nchar/nvarchar store 2 bytes per character.
func sqlServerTypeName(name string, maxLength, precision, scale int) string {
	switch strings.ToLower(name) {
	case "varchar", "char", "varbinary", "binary":
		if maxLength < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLength)
	case "nvarchar", "nchar":
		if maxLength < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLength/2)
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", name, precision, scale)
	case "datetime2", "datetimeoffset", "time":
		return fmt.Sprintf("%s(%d)", name, scale)
	default:
		return name
	}
}

func (d SQLServer) ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT i.name, i.is_unique, c.name
		FROM sys.indexes i
		JOIN sys.index_columns ic
			ON ic.object_id = i.object_id AND ic.index_id = i.index_id
			AND ic.is_included_column = 0
		JOIN sys.columns c
			ON c.object_id = ic.object_id AND c.column_id = ic.column_id
		WHERE i.object_id = OBJECT_ID(QUOTENAME(@p1) + N'.' + QUOTENAME(@p2))
			AND i.name IS NOT NULL AND i.type > 0
		ORDER BY i.name, ic.key_ordinal`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byName := map[string]*model.IndexInfo{}
	var order []string
	for rows.Next() {
		var name, column string
		var unique bool
		if err := rows.Scan(&name, &unique, &column); err != nil {
			return nil, err
		}
		ix, ok := byName[name]
		if !ok {
			ix = &model.IndexInfo{Name: name, Unique: unique, Columns: []string{}}
			byName[name] = ix
			order = append(order, name)
		}
		ix.Columns = append(ix.Columns, column)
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

func (d SQLServer) ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT fk.name, pc.name, rt.name, rc.name,
			fk.update_referential_action_desc, fk.delete_referential_action_desc
		FROM sys.foreign_keys fk
		JOIN sys.foreign_key_columns fkc ON fkc.constraint_object_id = fk.object_id
		JOIN sys.tables pt ON pt.object_id = fk.parent_object_id
		JOIN sys.schemas ps ON ps.schema_id = pt.schema_id
		JOIN sys.tables rt ON rt.object_id = fk.referenced_object_id
		JOIN sys.columns pc
			ON pc.object_id = fkc.parent_object_id AND pc.column_id = fkc.parent_column_id
		JOIN sys.columns rc
			ON rc.object_id = fkc.referenced_object_id AND rc.column_id = fkc.referenced_column_id
		WHERE ps.name = @p1 AND pt.name = @p2
		ORDER BY fk.name, fkc.constraint_column_id`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fks := []model.FKInfo{}
	ids := map[string]int{}
	for rows.Next() {
		var constraint string
		var fk model.FKInfo
		if err := rows.Scan(&constraint, &fk.FromColumn, &fk.ToTable, &fk.ToColumn,
			&fk.OnUpdate, &fk.OnDelete); err != nil {
			return nil, err
		}
		id, ok := ids[constraint]
		if !ok {
			id = len(ids)
			ids[constraint] = id
		}
		fk.ID = id
		fk.OnUpdate = sqlServerFKAction(fk.OnUpdate)
		fk.OnDelete = sqlServerFKAction(fk.OnDelete)
		fks = append(fks, fk)
	}
	return fks, rows.Err()
}

func (d SQLServer) ListIncomingForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.IncomingFK, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT pt.name, pc.name, rc.name,
			fk.update_referential_action_desc, fk.delete_referential_action_desc
		FROM sys.foreign_keys fk
		JOIN sys.foreign_key_columns fkc ON fkc.constraint_object_id = fk.object_id
		JOIN sys.tables pt ON pt.object_id = fk.parent_object_id
		JOIN sys.schemas ps ON ps.schema_id = pt.schema_id
		JOIN sys.tables rt ON rt.object_id = fk.referenced_object_id
		JOIN sys.schemas rs ON rs.schema_id = rt.schema_id
		JOIN sys.columns pc
			ON pc.object_id = fkc.parent_object_id AND pc.column_id = fkc.parent_column_id
		JOIN sys.columns rc
			ON rc.object_id = fkc.referenced_object_id AND rc.column_id = fkc.referenced_column_id
		WHERE rs.name = @p1 AND rt.name = @p2 AND ps.name = @p1
		ORDER BY pt.name, fk.name, fkc.constraint_column_id`, d.schema(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	incoming := []model.IncomingFK{}
	for rows.Next() {
		var fk model.IncomingFK
		if err := rows.Scan(&fk.FromTable, &fk.FromColumn, &fk.ToColumn,
			&fk.OnUpdate, &fk.OnDelete); err != nil {
			return nil, err
		}
		fk.OnUpdate = sqlServerFKAction(fk.OnUpdate)
		fk.OnDelete = sqlServerFKAction(fk.OnDelete)
		incoming = append(incoming, fk)
	}
	return incoming, rows.Err()
}

// sqlServerFKAction maps sys.foreign_keys *_desc values
// (NO_ACTION, CASCADE, SET_NULL, SET_DEFAULT) to SQL spellings.
func sqlServerFKAction(desc string) string {
	return strings.ReplaceAll(desc, "_", " ")
}

// ApplyReadOnly is best-effort (see the type comment): T-SQL has
// no session read-only switch, so this only pins the isolation
// level on one pooled connection. Layers 1-2 are the real guard.
func (SQLServer) ApplyReadOnly(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, "SET TRANSACTION ISOLATION LEVEL READ COMMITTED")
	if err != nil {
		return fmt.Errorf("apply read-only (best effort): %w", err)
	}
	return nil
}

// Classify reuses the shared classifier plus T-SQL specifics:
// MERGE is a mutation, EXEC/EXECUTE runs a procedure (unknown
// effects, so KindOther and read-only sessions reject it).
func (SQLServer) Classify(sqlText string) StmtKind {
	kind := Classify(sqlText)
	if kind != KindOther {
		return kind
	}
	word := firstKeyword(sqlText)
	switch word {
	case "MERGE":
		return KindUpdate
	case "EXEC", "EXECUTE":
		return KindOther
	}
	return kind
}

func firstKeyword(sqlText string) string {
	s := strings.TrimSpace(sqlText)
	for {
		switch {
		case strings.HasPrefix(s, "--"):
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				s = strings.TrimSpace(s[i+1:])
				continue
			}
			return ""
		case strings.HasPrefix(s, "/*"):
			if i := strings.Index(s, "*/"); i >= 0 {
				s = strings.TrimSpace(s[i+2:])
				continue
			}
			return ""
		}
		break
	}
	if i := strings.IndexAny(s, " \t\r\n(;"); i >= 0 {
		s = s[:i]
	}
	return strings.ToUpper(s)
}

func (SQLServer) ServerVersion(ctx context.Context, db *sql.DB) (string, error) {
	var version, edition sql.NullString
	err := db.QueryRowContext(ctx, `
		SELECT CAST(SERVERPROPERTY('ProductVersion') AS nvarchar(128)),
			CAST(SERVERPROPERTY('Edition') AS nvarchar(128))`).Scan(&version, &edition)
	if err != nil {
		return "", err
	}
	v := "SQL Server " + version.String
	if edition.Valid && edition.String != "" {
		v += " (" + edition.String + ")"
	}
	return strings.TrimSpace(v), nil
}
