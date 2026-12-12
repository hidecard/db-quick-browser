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
// shared with the dbqb CLI so both connect identically. v0.8.0
// adds passphrase-protected keys: the passphrase is resolved from
// the secrets store exactly like the SSH password and only ever
// exists transiently in memory.

// validateSSHProfile checks SSH fields when the tunnel is enabled.
// sshPassword/keyPassphrase are the resolved secrets (transient or
// stored) so the "key or password required" rule sees stored
// secrets too.
func validateSSHProfile(p model.Profile, sshPassword, keyPassphrase string) error {
	return connect.ValidateSSH(p, sshPassword, keyPassphrase)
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

// storedSSHKeyPassphrase returns the saved SSH key passphrase.
func (a *App) storedSSHKeyPassphrase(p model.Profile) string {
	if a.secrets == nil || p.SSHKeyPassphraseRef == "" {
		return ""
	}
	pw, err := a.secrets.Get(p.SSHKeyPassphraseRef)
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

// sshKeyPassphraseFor resolves the key passphrase the same way. A
// profile being saved with SSHClearKeyPassphrase resolves to ""
// (the stored one is about to be deleted).
func (a *App) sshKeyPassphraseFor(p model.Profile) string {
	if p.SSHKeyPassphrase != "" {
		return p.SSHKeyPassphrase
	}
	if p.SSHClearKeyPassphrase {
		return ""
	}
	if pw := a.storedSSHKeyPassphrase(p); pw != "" {
		return pw
	}
	if p.ID != 0 {
		if store, err := a.requireStore(); err == nil {
			if saved, err := store.GetProfile(p.ID); err == nil {
				return a.storedSSHKeyPassphrase(saved)
			}
		}
	}
	return ""
}

// InspectSSHKey reports whether a key file exists, parses, and is
// passphrase-protected, so the profile form can show the
// passphrase field only when needed. No key material is returned.
func (a *App) InspectSSHKey(path string) (model.SSHKeyInfo, error) {
	return sshtunnel.InspectKey(path), nil
}

// ClearSSHKeyPassphrase deletes a saved profile's stored key
// passphrase (secrets store + reference) and returns the updated
// profile. Clearing when none is stored is a no-op success.
func (a *App) ClearSSHKeyPassphrase(profileID int64) (model.Profile, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.Profile{}, err
	}
	profile, err := store.GetProfile(profileID)
	if err != nil {
		return model.Profile{}, mapError(err)
	}
	if profile.SSHKeyPassphraseRef != "" && a.secrets != nil {
		_ = a.secrets.Delete(profile.SSHKeyPassphraseRef)
	}
	profile.SSHKeyPassphraseRef = ""
	profile.SSHHasKeyPassphrase = false
	saved, err := store.SaveProfile(profile)
	if err != nil {
		return model.Profile{}, mapError(err)
	}
	saved.Password, saved.DraftToken, saved.SSHPassword, saved.SSHKeyPassphrase = "", "", "", ""
	saved.HasPassword = saved.SecretRef != ""
	saved.SSHHasPassword = saved.SSHSecretRef != ""
	saved.SSHHasKeyPassphrase = false
	return saved, nil
}

// openProfile opens the database pool, through an SSH tunnel when the
// profile enables one. The returned tunnel (nil without SSH) is owned
// by the caller: TestConnection closes it after the probe, a session
// closes it on Disconnect. On error everything opened is closed.
func (a *App) openProfile(p model.Profile, dialect drivers.Dialect,
	dbPassword, sshPassword, keyPassphrase string) (*sql.DB, *sshtunnel.Tunnel, error) {
	return connect.Open(p, dialect, dbPassword, sshPassword, keyPassphrase)
}
