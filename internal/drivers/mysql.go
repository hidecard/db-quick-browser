package drivers

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"dbquickbrowser/internal/model"

	"github.com/go-sql-driver/mysql"
)

// MySQL implements Dialect for MySQL / MariaDB servers.
type MySQL struct{}

func (MySQL) Name() string { return "mysql" }

// BuildMySQLConfig builds the driver config for a profile. Exported for
// tests: the password travels in the Config struct, never in a DSN string
// we format ourselves, so special characters in passwords need no escaping.
func BuildMySQLConfig(p model.Profile, secret string) (*mysql.Config, error) {
	host := strings.TrimSpace(p.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := p.Port
	if port <= 0 {
		port = 3306
	}
	connectTimeout := time.Duration(p.ConnectTimeoutSec) * time.Second
	if connectTimeout <= 0 {
		connectTimeout = 5 * time.Second
	}
	queryTimeout := time.Duration(p.QueryTimeoutSec) * time.Second
	if queryTimeout <= 0 {
		queryTimeout = 30 * time.Second
	}
	cfg := mysql.NewConfig()
	cfg.User = p.Username
	cfg.Passwd = secret
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(host, strconv.Itoa(port))
	cfg.DBName = p.Database
	cfg.ParseTime = true
	cfg.AllowNativePasswords = true
	// Matched-rows semantics: RowsAffected counts rows matched by the
	// WHERE clause, not rows whose values actually changed, so a no-op
	// UPDATE (setting a cell to its current value) still counts 1.
	// Phase 3 safe editing verifies affected == expected per statement
	// and rolls back on mismatch; without this, no-op edits would look
	// like missing rows on MySQL/MariaDB (SQLite/PostgreSQL already
	// report matched rows).
	cfg.ClientFoundRows = true
	cfg.Timeout = connectTimeout
	cfg.ReadTimeout = queryTimeout
	cfg.WriteTimeout = queryTimeout
	// charset=utf8mb4 via the driver option (SET NAMES utf8mb4 on connect).
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return nil, err
	}

	switch strings.ToLower(strings.TrimSpace(p.TLSMode)) {
	case "", "preferred":
		// Use TLS when the server offers it, fall back to plain.
		cfg.TLSConfig = "preferred"
	case "disable":
		cfg.TLSConfig = ""
	case "required":
		if strings.TrimSpace(p.TLSCAPath) == "" && strings.TrimSpace(p.TLSServerName) == "" {
			// "true" = TLS with full verification against system roots.
			cfg.TLSConfig = "true"
			break
		}
		if strings.TrimSpace(p.TLSCAPath) == "" {
			// SSH-tunnel connect: Addr is 127.0.0.1:<local port>, so the
			// driver's "true" would verify the certificate against
			// 127.0.0.1 and fail. Verify against the original database
			// host name instead (system roots, full verification).
			name := fmt.Sprintf("dbqb-%d", tlsConfigSeq.Add(1))
			tlsCfg := &tls.Config{ServerName: strings.TrimSpace(p.TLSServerName), MinVersion: tls.VersionTLS12}
			if err := mysql.RegisterTLSConfig(name, tlsCfg); err != nil {
				return nil, err
			}
			cfg.TLSConfig = name
			break
		}
		pem, err := os.ReadFile(p.TLSCAPath)
		if err != nil {
			return nil, model.NewError("tls_ca_unreadable",
				"Could not read the TLS CA file", err.Error(), false)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, model.NewError("tls_ca_invalid",
				"The TLS CA file does not contain a valid PEM certificate", p.TLSCAPath, false)
		}
		name := fmt.Sprintf("dbqb-%d", tlsConfigSeq.Add(1))
		// TLSServerName (SSH tunnel: host is 127.0.0.1) wins over the
		// dial host for certificate verification.
		serverName := host
		if strings.TrimSpace(p.TLSServerName) != "" {
			serverName = strings.TrimSpace(p.TLSServerName)
		}
		tlsCfg := &tls.Config{RootCAs: pool, ServerName: serverName, MinVersion: tls.VersionTLS12}
		if err := mysql.RegisterTLSConfig(name, tlsCfg); err != nil {
			return nil, err
		}
		cfg.TLSConfig = name
	default:
		return nil, model.NewError("invalid_profile",
			"Unknown TLS mode: "+p.TLSMode+" (use disable, preferred or required)", "", false)
	}
	return cfg, nil
}

// tlsConfigSeq makes registered TLS config names unique: the mysql driver
// keeps them in a process-global registry keyed by name, and two profiles
// may use different CA files for the same host.
var tlsConfigSeq atomic.Int64

// readOnlyConnector wraps a driver.Connector so every new pooled
// connection starts its session read-only.
//
// Why a connector wrapper instead of one ApplyReadOnly exec: database/sql
// pools connections and opens new ones lazily, and SET SESSION TRANSACTION
// READ ONLY is per-session state. Running it once after Open would only
// cover the first connection the pool happens to create; later pooled
// connections would silently be writable. Hooking Connect() covers every
// connection the pool ever opens for this profile (layer 3 of the
// read-only guard).
type readOnlyConnector struct {
	base driver.Connector
}

func (c readOnlyConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err := execOnConn(ctx, conn, "SET SESSION TRANSACTION READ ONLY"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("apply read-only session: %w", err)
	}
	return conn, nil
}

func (c readOnlyConnector) Driver() driver.Driver { return c.base.Driver() }

// execOnConn runs a no-arg statement on a raw driver connection.
func execOnConn(ctx context.Context, conn driver.Conn, query string) error {
	if ec, ok := conn.(driver.ExecerContext); ok {
		_, err := ec.ExecContext(ctx, query, nil)
		return err
	}
	//lint:ignore SA1019 fallback for drivers without ExecerContext; the context path above is preferred
	if ex, ok := conn.(driver.Execer); ok {
		_, err := ex.Exec(query, nil)
		return err
	}
	stmt, err := conn.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	//lint:ignore SA1019 fallback for drivers without StmtExecContext
	_, err = stmt.Exec(nil)
	return err
}

// Open builds the pool. Read-only profiles get the readOnlyConnector so
// every pooled session refuses writes at the server.
func (MySQL) Open(p model.Profile, secret string) (*sql.DB, error) {
	cfg, err := BuildMySQLConfig(p, secret)
	if err != nil {
		return nil, err
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	if p.ReadOnly {
		connector = readOnlyConnector{base: connector}
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

// QuoteIdent backtick-quotes an identifier, doubling embedded backticks.
func (MySQL) QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func (MySQL) Placeholder(int) string { return "?" }

func (d MySQL) SearchExpr(c model.ColumnInfo, placeholder string) string {
	// MySQL string literals process backslash escapes, so the ESCAPE
	// character must be written doubled in the SQL text to mean one
	// literal backslash.
	return d.QuoteIdent(c.Name) + " LIKE " + placeholder + ` ESCAPE '\\'`
}

func (MySQL) ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT TABLE_NAME, TABLE_TYPE, TABLE_ROWS
		FROM INFORMATION_SCHEMA.TABLES
		WHERE TABLE_SCHEMA = DATABASE()
		ORDER BY TABLE_TYPE, TABLE_NAME`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := []model.TableInfo{}
	for rows.Next() {
		var name, tableType string
		var estimate sql.NullInt64
		if err := rows.Scan(&name, &tableType, &estimate); err != nil {
			return nil, err
		}
		t := model.TableInfo{Name: name, Type: "table", RowEstimate: -1}
		if tableType == "VIEW" {
			t.Type = "view"
		} else if estimate.Valid {
			t.RowEstimate = estimate.Int64
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func (MySQL) ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.COLUMN_NAME, c.COLUMN_TYPE, c.IS_NULLABLE, c.COLUMN_DEFAULT, c.COLUMN_KEY,
			COALESCE(pk.SEQ_IN_INDEX, 0)
		FROM INFORMATION_SCHEMA.COLUMNS c
		LEFT JOIN INFORMATION_SCHEMA.STATISTICS pk
			ON pk.TABLE_SCHEMA = c.TABLE_SCHEMA AND pk.TABLE_NAME = c.TABLE_NAME
			AND pk.COLUMN_NAME = c.COLUMN_NAME AND pk.INDEX_NAME = 'PRIMARY'
		WHERE c.TABLE_SCHEMA = DATABASE() AND c.TABLE_NAME = ?
		ORDER BY c.ORDINAL_POSITION`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := []model.ColumnInfo{}
	for rows.Next() {
		var c model.ColumnInfo
		var nullable, columnKey string
		var dflt sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &nullable, &dflt, &columnKey, &c.PKPosition); err != nil {
			return nil, err
		}
		c.NotNull = nullable == "NO"
		c.PK = columnKey == "PRI"
		if !c.PK {
			c.PKPosition = 0
		}
		if dflt.Valid {
			c.HasDefault = true
			c.DefaultValue = dflt.String
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (MySQL) ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT INDEX_NAME, NON_UNIQUE, SEQ_IN_INDEX, COLUMN_NAME
		FROM INFORMATION_SCHEMA.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
		ORDER BY INDEX_NAME, SEQ_IN_INDEX`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byName := map[string]*model.IndexInfo{}
	var order []string
	for rows.Next() {
		var name string
		var nonUnique, seq int
		var column sql.NullString
		if err := rows.Scan(&name, &nonUnique, &seq, &column); err != nil {
			return nil, err
		}
		ix, ok := byName[name]
		if !ok {
			ix = &model.IndexInfo{Name: name, Unique: nonUnique == 0, Columns: []string{}}
			byName[name] = ix
			order = append(order, name)
		}
		if column.Valid {
			ix.Columns = append(ix.Columns, column.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(order)
	indexes := []model.IndexInfo{}
	for _, name := range order {
		indexes = append(indexes, *byName[name])
	}
	return indexes, nil
}

func (MySQL) ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT k.CONSTRAINT_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_NAME,
			k.REFERENCED_COLUMN_NAME, r.UPDATE_RULE, r.DELETE_RULE
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE k
		JOIN INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS r
			ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA
			AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME
		WHERE k.TABLE_SCHEMA = DATABASE() AND k.TABLE_NAME = ?
			AND k.REFERENCED_TABLE_NAME IS NOT NULL
		ORDER BY k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, table)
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
		fks = append(fks, fk)
	}
	return fks, rows.Err()
}

// ApplyReadOnly sets the current pooled connection's session read-only.
// Open already wraps the connector for read-only profiles; this covers a
// session switched to read-only after opening.
func (MySQL) ApplyReadOnly(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY")
	if err != nil {
		return fmt.Errorf("apply read-only: %w", err)
	}
	return nil
}

func (MySQL) Classify(sqlText string) StmtKind { return Classify(sqlText) }

func (MySQL) ServerVersion(ctx context.Context, db *sql.DB) (string, error) {
	var v string
	err := db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&v)
	return v, err
}

// ListIncomingForeignKeys returns FKs in other tables referencing table.
func (MySQL) ListIncomingForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.IncomingFK, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT k.TABLE_NAME, k.COLUMN_NAME, k.REFERENCED_COLUMN_NAME,
			r.UPDATE_RULE, r.DELETE_RULE
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE k
		JOIN INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS r
			ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA
			AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME
		WHERE k.TABLE_SCHEMA = DATABASE() AND k.REFERENCED_TABLE_NAME = ?
		ORDER BY k.TABLE_NAME, k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, table)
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
		incoming = append(incoming, fk)
	}
	return incoming, rows.Err()
}
