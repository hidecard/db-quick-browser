// Package connect opens a database pool for a profile, through an
// SSH tunnel when the profile enables one. It is shared by the
// desktop app (internal/app) and the dbqb CLI (internal/cli) so both
// connect identically — same tunnel rewrite, same TLS server-name
// handling, same validation.
package connect

import (
	"database/sql"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/sshtunnel"
)

// ValidateSSH checks SSH fields when the tunnel is enabled.
// sshPassword/keyPassphrase are the resolved secrets (transient or
// stored) so the "key or password required" rule sees stored
// secrets too.
func ValidateSSH(p model.Profile, sshPassword, keyPassphrase string) error {
	if !p.SSHEnabled {
		return nil
	}
	driver := strings.ToLower(strings.TrimSpace(p.Driver))
	if driver == "" || driver == "sqlite" {
		return model.NewError("invalid_ssh",
			"SSH tunnel is only available for MySQL, PostgreSQL, SQL Server and Oracle profiles (SQLite is a local file)", "", false)
	}
	if driver == "redis" || driver == "mongodb" {
		return model.NewError("invalid_ssh",
			"SSH tunnel is not available for Redis/MongoDB profiles yet", "", false)
	}
	cfg := sshtunnel.ConfigFromProfile(p, sshPassword, keyPassphrase)
	return cfg.Validate()
}

// Open opens the database pool, through an SSH tunnel when the
// profile enables one. The returned tunnel (nil without SSH) is
// owned by the caller and must be closed with the pool. On error
// everything opened is closed.
//
// TLS over the tunnel: the driver dials 127.0.0.1:<local port>, so
// certificate verification would use the loopback name unless told
// otherwise. Open sets Profile.TLSServerName to the original
// database host; the MySQL driver then verifies against that name
// (both system-roots and custom-CA modes). PostgreSQL sslmode=require
// / verify-ca do not check the hostname, so they work unchanged.
// MySQL "preferred" does not verify either (driver behaviour).
func Open(p model.Profile, dialect drivers.Dialect,
	dbPassword, sshPassword, keyPassphrase string) (*sql.DB, *sshtunnel.Tunnel, error) {

	if !p.SSHEnabled {
		db, err := dialect.Open(p, dbPassword)
		return db, nil, err
	}
	if err := ValidateSSH(p, sshPassword, keyPassphrase); err != nil {
		return nil, nil, err
	}
	cfg := sshtunnel.ConfigFromProfile(p, sshPassword, keyPassphrase)
	tunnel, err := sshtunnel.Dial(cfg)
	if err != nil {
		return nil, nil, err
	}
	// Rewrite the endpoint to the tunnel's local end; keep the
	// original host for TLS certificate verification.
	effective := p
	effective.TLSServerName = cfg.RemoteHost
	effective.Host = "127.0.0.1"
	effective.Port = tunnel.LocalPort()
	effective.SSHPassword = ""
	effective.SSHKeyPassphrase = ""
	db, err := dialect.Open(effective, dbPassword)
	if err != nil {
		tunnel.Close()
		return nil, nil, err
	}
	return db, tunnel, nil
}
