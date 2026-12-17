package model

// EditionStatus is the Settings > Edition display state. Community
// is the default and the fallback for any missing/invalid/expired
// licence; existing MIT features are never gated by it.
type EditionStatus struct {
	Edition       string   `json:"edition"` // community | professional | team
	Licensed      bool     `json:"licensed"`
	Licensee      string   `json:"licensee,omitempty"`
	LicenseID     string   `json:"licenseId,omitempty"`
	Seats         int      `json:"seats,omitempty"`
	IssuedAt      string   `json:"issuedAt,omitempty"`
	ExpiresAt     string   `json:"expiresAt,omitempty"`
	Features      []string `json:"features,omitempty"` // entitled future-Pro feature IDs
	Expired       bool     `json:"expired,omitempty"`
	KeyConfigured bool     `json:"keyConfigured"` // build embeds a licence public key
	Message       string   `json:"message,omitempty"`
}
