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

	_ "github.com/sijms/go-ora/v2" // registers the "oracle" database/sql driver (pure Go, no Instant Client)
)

// Oracle implements Dialect for Oracle Database (12.2+, verified
// against Oracle Database Free 23ai in CI) via the pure-Go go-ora
// driver. The profile's Database field is the service name (or
// "sid:<SID>" for a SID connection); Schema is the owner whose
// objects are browsed, defaulting to the login user upper-cased
// (Oracle stores unquoted identifiers in upper case). Identifiers
// are double-quoted, binds are :N, paging is OFFSET/FETCH.
//
// Read-only honesty: Oracle has no session-level read-only switch.
// Read-only profiles rely on layer 1 (UI disables mutations) and
// layer 2 (backend Classify rejects non-SELECT before execution);
// layer 3 is SET TRANSACTION READ ONLY on a single-connection pool
// (ApplyReadOnly), which makes the database itself refuse DML for
// that transaction. A COMMIT/ROLLBACK would end it, but layer 2
// rejects transaction control too. For a hard guarantee use a
// login with only SELECT grants.
//
// TLS honesty: go-ora cannot try TCPS then fall back to plain, so
// TLS mode "preferred" (the profile default) connects plain, like
// the Redis/MongoDB browsers. "required" uses TCPS with
// certificate verification; TLSCAPath, when set, is passed as the
// Oracle wallet directory. "disable" is plain, explicitly.
type Oracle struct {
	Schema   string // owner; default upper-cased Username
	Username string
}

func (Oracle) Name() string { return "oracle" }

func (d Oracle) owner() string {
	if strings.TrimSpace(d.Schema) != "" {
		return strings.TrimSpace(d.Schema)
	}
	return strings.ToUpper(strings.TrimSpace(d.Username))
}

// BuildOracleDSN builds a go-ora URL DSN for a profile. Exported
// for tests. The password travels in URL userinfo (percent-escaped
// by net/url); callers must never log the result.
func BuildOracleDSN(p model.Profile, secret string) (string, error) {
	host := strings.TrimSpace(p.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := p.Port
	if port <= 0 {
		port = 1521
	}
	connectTimeout := p.ConnectTimeoutSec
	if connectTimeout <= 0 {
		connectTimeout = 5
	}
	q := url.Values{}
	q.Set("connect timeout", strconv.Itoa(connectTimeout))
	q.Set("prefetch_rows", "100")
	service := strings.TrimSpace(p.Database)
	if sid, ok := strings.CutPrefix(service, "sid:"); ok {
		// SID connection: go-ora prefers SID over service name.
		q.Set("SID", strings.TrimSpace(sid))
		service = ""
	}
	switch strings.ToLower(strings.TrimSpace(p.TLSMode)) {
	case "", "preferred", "disable":
		// Plain listener; see the type comment.
	case "required":
		q.Set("ssl", "true")
		q.Set("ssl verify", "true")
		if strings.TrimSpace(p.TLSCAPath) != "" {
			q.Set("wallet", strings.TrimSpace(p.TLSCAPath))
		}
	default:
		return "", model.NewError("invalid_profile",
			"Unknown TLS mode: "+p.TLSMode+" (use disable, preferred or required)", "", false)
	}
	u := &url.URL{
		Scheme:   "oracle",
		Host:     net.JoinHostPort(host, strconv.Itoa(port)),
		Path:     "/" + service,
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

// Open builds the pool (5 connections, per SPEC; 1 when read-only
// so SET TRANSACTION READ ONLY covers every statement).
func (d Oracle) Open(p model.Profile, secret string) (*sql.DB, error) {
	dsn, err := BuildOracleDSN(p, secret)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		return nil, err
	}
	if p.ReadOnly {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(5)
	}
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

// QuoteIdent double-quotes an identifier, doubling embedded
// quotes (the Oracle/SQL-standard escape). Names come from
// introspection, so their stored case is preserved.
func (Oracle) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (Oracle) Placeholder(n int) string { return ":" + strconv.Itoa(n) }

func (d Oracle) SearchExpr(c model.ColumnInfo, placeholder string) string {
	// Oracle LIKE is case-sensitive; fold both sides for the
	// quick search. ESCAPE '\' makes \% \_ \[ \] literal
	// (query.escapeLike escapes all of them).
	return "UPPER(" + d.QuoteIdent(c.Name) + ") LIKE UPPER(" + placeholder + `) ESCAPE '\'`
}

// PageClause implements OffsetPager: Oracle 12c+ row limiting.
// ORDER BY 1 keeps the clause valid and deterministic enough for
// capped reads when the query has no sort of its own.
func (Oracle) PageClause(limitPlaceholder, offsetPlaceholder string, hasOrder bool) string {
	clause := ""
	if !hasOrder {
		clause += " ORDER BY 1"
	}
	return clause + " OFFSET " + offsetPlaceholder + " ROWS FETCH NEXT " +
		limitPlaceholder + " ROWS ONLY"
}

func (d Oracle) ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT table_name, 'table', NVL(num_rows, -1)
		FROM all_tables WHERE owner = :1
		UNION ALL
		SELECT view_name, 'view', -1
		FROM all_views WHERE owner = :1
		ORDER BY 2, 1`, d.owner())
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

func (d Oracle) ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error) {
	// DATA_DEFAULT_VC (12.2+) avoids the LONG DATA_DEFAULT column,
	// which most drivers cannot fetch reliably.
	rows, err := db.QueryContext(ctx, `
		SELECT c.column_name, c.data_type, c.data_length, c.char_length,
			c.data_precision, c.data_scale, c.nullable, c.data_default_vc,
			NVL(pk.position, 0)
		FROM all_tab_columns c
		LEFT JOIN (
			SELECT cc.column_name, cc.position
			FROM all_constraints con
			JOIN all_cons_columns cc
				ON cc.owner = con.owner
				AND cc.constraint_name = con.constraint_name
			WHERE con.owner = :1 AND con.table_name = :2
				AND con.constraint_type = 'P'
		) pk ON pk.column_name = c.column_name
		WHERE c.owner = :1 AND c.table_name = :2
		ORDER BY c.column_id`, d.owner(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := []model.ColumnInfo{}
	for rows.Next() {
		var c model.ColumnInfo
		var typeName, nullable string
		var dataLength, charLength int64
		var precision, scale sql.NullInt64
		var dflt sql.NullString
		if err := rows.Scan(&c.Name, &typeName, &dataLength, &charLength,
			&precision, &scale, &nullable, &dflt, &c.PKPosition); err != nil {
			return nil, err
		}
		c.Type = oracleTypeName(typeName, dataLength, charLength, precision, scale)
		c.NotNull = nullable == "N"
		c.PK = c.PKPosition > 0
		if dflt.Valid && strings.TrimSpace(dflt.String) != "" {
			c.HasDefault = true
			c.DefaultValue = strings.TrimSpace(dflt.String)
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

// oracleTypeName renders e.g. VARCHAR2(100), NUMBER(10,2),
// TIMESTAMP(6) from ALL_TAB_COLUMNS metadata. The rendered form
// is valid Oracle DDL, so backup reconstruction can reuse it.
func oracleTypeName(name string, dataLength, charLength int64,
	precision, scale sql.NullInt64) string {
	upper := strings.ToUpper(strings.TrimSpace(name))
	switch {
	case strings.Contains(upper, "VARCHAR"), strings.Contains(upper, "CHAR"):
		n := charLength
		if n <= 0 {
			n = dataLength
		}
		if n > 0 {
			return fmt.Sprintf("%s(%d)", upper, n)
		}
		return upper
	case upper == "NUMBER":
		if precision.Valid {
			if scale.Valid && scale.Int64 != 0 {
				return fmt.Sprintf("NUMBER(%d,%d)", precision.Int64, scale.Int64)
			}
			return fmt.Sprintf("NUMBER(%d)", precision.Int64)
		}
		return "NUMBER"
	case upper == "RAW":
		if dataLength > 0 {
			return fmt.Sprintf("RAW(%d)", dataLength)
		}
		return upper
	case strings.HasPrefix(upper, "TIMESTAMP"), strings.HasPrefix(upper, "INTERVAL"):
		// ALL_TAB_COLUMNS already spells these with precision in
		// data_type on modern Oracle (e.g. "TIMESTAMP(6)").
		return upper
	default:
		return upper
	}
}

func (d Oracle) ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT i.index_name, i.uniqueness, ic.column_name
		FROM all_indexes i
		JOIN all_ind_columns ic
			ON ic.index_owner = i.owner AND ic.index_name = i.index_name
		WHERE i.table_owner = :1 AND i.table_name = :2
		ORDER BY i.index_name, ic.column_position`, d.owner(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byName := map[string]*model.IndexInfo{}
	var order []string
	for rows.Next() {
		var name, uniqueness, column string
		if err := rows.Scan(&name, &uniqueness, &column); err != nil {
			return nil, err
		}
		ix, ok := byName[name]
		if !ok {
			ix = &model.IndexInfo{Name: name,
				Unique: uniqueness == "UNIQUE", Columns: []string{}}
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

func (d Oracle) ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT con.constraint_name, cc.column_name, rcon.table_name,
			rcc.column_name, con.delete_rule
		FROM all_constraints con
		JOIN all_cons_columns cc
			ON cc.owner = con.owner
			AND cc.constraint_name = con.constraint_name
		JOIN all_constraints rcon
			ON rcon.owner = con.r_owner
			AND rcon.constraint_name = con.r_constraint_name
		JOIN all_cons_columns rcc
			ON rcc.owner = rcon.owner
			AND rcc.constraint_name = rcon.constraint_name
			AND rcc.position = cc.position
		WHERE con.owner = :1 AND con.table_name = :2
			AND con.constraint_type = 'R'
		ORDER BY con.constraint_name, cc.position`, d.owner(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fks := []model.FKInfo{}
	ids := map[string]int{}
	for rows.Next() {
		var constraint, deleteRule string
		var fk model.FKInfo
		if err := rows.Scan(&constraint, &fk.FromColumn, &fk.ToTable,
			&fk.ToColumn, &deleteRule); err != nil {
			return nil, err
		}
		id, ok := ids[constraint]
		if !ok {
			id = len(ids)
			ids[constraint] = id
		}
		fk.ID = id
		// Oracle has no ON UPDATE action.
		fk.OnUpdate = "NO ACTION"
		fk.OnDelete = oracleFKAction(deleteRule)
		fks = append(fks, fk)
	}
	return fks, rows.Err()
}

func (d Oracle) ListIncomingForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.IncomingFK, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT con.table_name, cc.column_name, rcc.column_name,
			con.delete_rule
		FROM all_constraints con
		JOIN all_cons_columns cc
			ON cc.owner = con.owner
			AND cc.constraint_name = con.constraint_name
		JOIN all_constraints rcon
			ON rcon.owner = con.r_owner
			AND rcon.constraint_name = con.r_constraint_name
		JOIN all_cons_columns rcc
			ON rcc.owner = rcon.owner
			AND rcc.constraint_name = rcon.constraint_name
			AND rcc.position = cc.position
		WHERE rcon.owner = :1 AND rcon.table_name = :2
			AND con.owner = :1 AND con.constraint_type = 'R'
		ORDER BY con.table_name, con.constraint_name, cc.position`,
		d.owner(), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	incoming := []model.IncomingFK{}
	for rows.Next() {
		var deleteRule string
		var fk model.IncomingFK
		if err := rows.Scan(&fk.FromTable, &fk.FromColumn, &fk.ToColumn,
			&deleteRule); err != nil {
			return nil, err
		}
		fk.OnUpdate = "NO ACTION"
		fk.OnDelete = oracleFKAction(deleteRule)
		incoming = append(incoming, fk)
	}
	return incoming, rows.Err()
}

// oracleFKAction maps ALL_CONSTRAINTS.DELETE_RULE (CASCADE,
// SET NULL, NO ACTION) — already SQL spellings.
func oracleFKAction(rule string) string {
	if strings.TrimSpace(rule) == "" {
		return "NO ACTION"
	}
	return strings.ToUpper(strings.TrimSpace(rule))
}

// ApplyReadOnly starts a read-only transaction on the pool's
// single connection (Open pins read-only Oracle pools to one
// connection). The database then refuses DML with ORA-01456 until
// the transaction ends; layer 2 rejects COMMIT/ROLLBACK, so the
// transaction — and the refusal — lasts for the session. See the
// type comment for the honest limits.
func (Oracle) ApplyReadOnly(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
		return fmt.Errorf("apply read-only (SET TRANSACTION READ ONLY): %w", err)
	}
	return nil
}

// Classify reuses the shared classifier plus Oracle specifics:
// PL/SQL blocks (BEGIN/DECLARE) are KindOther so read-only
// sessions reject them, and SELECT ... FOR UPDATE takes row locks
// so it is not a plain read either.
func (Oracle) Classify(sqlText string) StmtKind {
	kind := Classify(sqlText)
	if kind == KindSelect {
		upper := strings.ToUpper(stripStringLiterals(sqlText))
		if containsWord(upper, "FOR") && containsWord(upper, "UPDATE") &&
			strings.Contains(upper, "FOR UPDATE") {
			return KindOther
		}
	}
	return kind
}

func (Oracle) ServerVersion(ctx context.Context, db *sql.DB) (string, error) {
	var banner sql.NullString
	err := db.QueryRowContext(ctx, `
		SELECT banner FROM v$version
		WHERE banner LIKE 'Oracle%' FETCH FIRST 1 ROW ONLY`).Scan(&banner)
	if err == nil && banner.Valid && banner.String != "" {
		return strings.TrimSpace(banner.String), nil
	}
	// v$version needs privileges some app users lack in a PDB.
	var version sql.NullString
	err = db.QueryRowContext(ctx, `
		SELECT version FROM product_component_version
		WHERE product LIKE 'Oracle%' FETCH FIRST 1 ROW ONLY`).Scan(&version)
	if err != nil {
		return "", err
	}
	return "Oracle Database " + strings.TrimSpace(version.String), nil
}
