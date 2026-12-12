package app

import (
	"database/sql"

	"dbquickbrowser/internal/connect"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/sshtunnel"
)

// v1.5 SSH tunnel wiring: SSH secret resolution for the app. The
// tunnel open/validate logic itself lives in internal/connect,
// shared with the dbqb CLI so both connect identically.

// validateSSHProfile checks SSH fields when the tunnel is enabled.
// sshPassword is the resolved secret (transient or stored) so the
// "key or password required" rule sees stored passwords too.
func validateSSHProfile(p model.Profile, sshPassword string) error {
	return connect.ValidateSSH(p, sshPassword)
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
	return connect.Open(p, dialect, dbPassword, sshPassword)
}
