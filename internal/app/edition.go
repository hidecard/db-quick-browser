package app

import (
	"os"
	"path/filepath"
	"time"

	"dbquickbrowser/internal/edition"
	"dbquickbrowser/internal/license"
	"dbquickbrowser/internal/model"
)

// Phase 15 open-core foundation: edition status + offline licence
// import. The Community build registers no Professional modules and
// (until Smith generates a production key pair offline) embeds no
// licence public key, so status is simply Community. A missing,
// invalid or expired licence always falls back to Community and
// never gates existing MIT features or user data.

func (a *App) licensePath() (string, bool) {
	if a.store == nil {
		return "", false
	}
	return filepath.Join(filepath.Dir(a.store.Path()), "license.json"), true
}

func (a *App) editionStatus() model.EditionStatus {
	pub, keyConfigured := license.EmbeddedPublicKey()
	status := model.EditionStatus{Edition: edition.Community, KeyConfigured: keyConfigured}
	path, ok := a.licensePath()
	if !ok {
		edition.Default.SetEntitlement("", nil, false)
		return status
	}
	data, err := os.ReadFile(path) // #nosec G304 -- fixed path next to app.db
	if err != nil {
		edition.Default.SetEntitlement("", nil, false)
		return status
	}
	res := license.Verify(pub, data, time.Now())
	status.Licensee = res.Payload.Licensee
	status.LicenseID = res.Payload.LicenseID
	status.Seats = res.Payload.Seats
	status.IssuedAt = res.Payload.IssuedAt
	status.ExpiresAt = res.Payload.ExpiresAt
	status.Features = res.Payload.Features
	status.Expired = res.Expired
	if res.Valid {
		status.Edition = res.Payload.Edition
		status.Licensed = true
		edition.Default.SetEntitlement(res.Payload.Edition, res.Payload.Features, true)
	} else {
		status.Message = res.Reason
		edition.Default.SetEntitlement("", nil, false)
	}
	return status
}

// GetEditionStatus reports the effective edition for Settings.
func (a *App) GetEditionStatus() model.EditionStatus {
	return a.editionStatus()
}

// ImportLicense stores a licence file's contents (read by the
// frontend file picker) next to app.db and returns the new status.
// An invalid licence is stored as-is so its reason can be shown, but
// it entitles nothing: status stays Community.
func (a *App) ImportLicense(content string) (model.EditionStatus, error) {
	path, ok := a.licensePath()
	if !ok {
		return model.EditionStatus{}, model.NewError("storage_unavailable",
			"App storage could not be opened", "", true)
	}
	if len(content) > 64*1024 {
		return model.EditionStatus{}, model.NewError("license_too_large",
			"Licence file is too large", "A licence file is a small JSON document.", true)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { // #nosec G703 -- fixed license.json path next to app.db
		return model.EditionStatus{}, model.NewError("license_write_failed",
			"Could not store the licence file", err.Error(), true)
	}
	return a.editionStatus(), nil
}

// RemoveLicense deletes the stored licence, back to Community.
func (a *App) RemoveLicense() (model.EditionStatus, error) {
	path, ok := a.licensePath()
	if !ok {
		return model.EditionStatus{}, model.NewError("storage_unavailable",
			"App storage could not be opened", "", true)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return model.EditionStatus{}, model.NewError("license_remove_failed",
			"Could not remove the licence file", err.Error(), true)
	}
	return a.editionStatus(), nil
}
