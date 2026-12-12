package app

import (
	"database/sql"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/sshtunnel"
)

// v1.5 SSH tunnel wiring: profile validation, SSH secret resolution
// and opening a database connection through a tunnel.
//
// TLS over the tunnel: the driver dials 127.0.0.1:<local port>, so
// certificate verification would use the loopback name unless told
// otherwise. openProfile sets Profile.TLSServerName to the original
// database host; the MySQL driver then verifies against that name
// (both system-roots and custom-CA modes). PostgreSQL sslmode=require
// / verify-ca do not check the hostname, so they work unchanged.
// MySQL "preferred" does not verify either (driver behaviour).

// validateSSHProfile checks SSH fields when the tunnel is enabled.
// sshPassword is the resolved secret (transient or stored) so the
// "key or password required" rule sees stored passwords too.
func validateSSHProfile(p model.Profile, sshPassword string) error {
	if !p.SSHEnabled {
		return nil
	}
	driver := strings.ToLower(strings.TrimSpace(p.Driver))
	if driver == "" || driver == "sqlite" {
		return model.NewError("invalid_ssh",
			"SSH tunnel is only available for MySQL, PostgreSQL and SQL Server profiles (SQLite is a local file)", "", false)
	}
	if driver == "redis" || driver == "mongodb" {
		return model.NewError("invalid_ssh",
			"SSH tunnel is not available for Redis/MongoDB profiles yet", "", false)
	}
	cfg := sshtunnel.ConfigFromProfile(p, sshPassword)
	return cfg.Validate()
}

// storedSSHSecret returns the saved SSH password for a profile.
func (a *App) storedSSHSecret(p model.Profile) string {
	if a.secrets == nil || p.SSHSecretRef == "" {
		return ""
	}
	pw, err := a.secrets.Get(p.SSHSecretRef)
	if err != nil {
		return ""
	}
	return pw
}

// sshPasswordFor resolves the SSH password: explicit transient field,
// stored secret by ref, or the saved profile's stored secret by ID.
func (a *App) sshPasswordFor(p model.Profile) string {
	if p.SSHPassword != "" {
		return p.SSHPassword
	}
	if pw := a.storedSSHSecret(p); pw != "" {
		return pw
	}
	if p.ID != 0 {
		if store, err := a.requireStore(); err == nil {
			if saved, err := store.GetProfile(p.ID); err == nil {
				return a.storedSSHSecret(saved)
			}
		}
	}
	return ""
}

// openProfile opens the database pool, through an SSH tunnel when the
// profile enables one. The returned tunnel (nil without SSH) is owned
// by the caller: TestConnection closes it after the probe, a session
// closes it on Disconnect. On error everything opened is closed.
func (a *App) openProfile(p model.Profile, dialect drivers.Dialect,
	dbPassword, sshPassword string) (*sql.DB, *sshtunnel.Tunnel, error) {

	if !p.SSHEnabled {
		db, err := dialect.Open(p, dbPassword)
		return db, nil, err
	}
	if err := validateSSHProfile(p, sshPassword); err != nil {
		return nil, nil, err
	}
	cfg := sshtunnel.ConfigFromProfile(p, sshPassword)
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
	db, err := dialect.Open(effective, dbPassword)
	if err != nil {
		tunnel.Close()
		return nil, nil, err
	}
	return db, tunnel, nil
}
