// Package license verifies offline Ed25519-signed licence files.
//
// A licence is a small JSON envelope: a payload (licensee, edition,
// seats, expiry, entitled feature IDs) plus a base64 Ed25519
// signature over the canonical payload bytes. Verification is local
// only: no phone-home, no hardware fingerprint, no account. The
// private signing key never lives in this repo or in CI; it stays on
// Smith's offline machine (see tools/licensegen and
// docs/EDITIONS.md). Builds embed only the public key, injected at
// build time via -ldflags -X; a build without a public key simply
// stays on the free Community edition.
//
// Failure is always graceful: a missing, malformed, tampered or
// expired licence means Community edition. It never locks the user
// out of existing (MIT) features or their own data.
package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// PublicKeyBase64 is the base64 Ed25519 public key for licence
// verification, injected at build time:
//
//	-ldflags "-X dbquickbrowser/internal/license.PublicKeyBase64=<base64>"
//
// Empty in Community/dev builds: no licence can verify, which is
// correct until Smith generates a production key pair offline.
var PublicKeyBase64 string

// Payload is the signed content of a licence file.
type Payload struct {
	Version   int      `json:"version"` // format version, currently 1
	LicenseID string   `json:"licenseId"`
	Licensee  string   `json:"licensee"`
	Edition   string   `json:"edition"` // professional | team
	Seats     int      `json:"seats"`
	IssuedAt  string   `json:"issuedAt"`  // RFC3339
	ExpiresAt string   `json:"expiresAt"` // RFC3339
	Features  []string `json:"features"`  // entitled feature IDs (internal/edition)
}

// Envelope is the licence file format on disk.
type Envelope struct {
	Payload   Payload `json:"payload"`
	Signature string  `json:"signature"` // base64 Ed25519 signature
}

// Result is the outcome of verification. Valid=false always means
// "fall back to Community"; Reason explains why, for display.
type Result struct {
	Valid   bool
	Expired bool
	Payload Payload
	Reason  string
}

const signingPrefix = "dbes-license-v1\n"

// SigningBytes returns the canonical bytes that are signed. Struct
// field order in encoding/json is deterministic, so signer and
// verifier agree without a custom canonicaliser.
func SigningBytes(p Payload) ([]byte, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return append([]byte(signingPrefix), b...), nil
}

// Sign creates a signed envelope. Used by tools/licensegen on the
// offline signing machine, and by tests with clearly-labelled test
// keys. Never call this in the shipped app with a real key.
func Sign(priv ed25519.PrivateKey, p Payload) (Envelope, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return Envelope{}, fmt.Errorf("license: bad private key size")
	}
	if err := p.validateShape(); err != nil {
		return Envelope{}, err
	}
	msg, err := SigningBytes(p)
	if err != nil {
		return Envelope{}, err
	}
	sig := ed25519.Sign(priv, msg)
	return Envelope{Payload: p, Signature: base64.StdEncoding.EncodeToString(sig)}, nil
}

func (p Payload) validateShape() error {
	if p.Version != 1 {
		return fmt.Errorf("license: unsupported format version %d", p.Version)
	}
	if strings.TrimSpace(p.LicenseID) == "" || strings.TrimSpace(p.Licensee) == "" {
		return fmt.Errorf("license: licenseId and licensee are required")
	}
	if p.Edition != "professional" && p.Edition != "team" {
		return fmt.Errorf("license: edition must be professional or team, got %q", p.Edition)
	}
	if p.Seats < 1 {
		return fmt.Errorf("license: seats must be at least 1")
	}
	issued, err := time.Parse(time.RFC3339, p.IssuedAt)
	if err != nil {
		return fmt.Errorf("license: issuedAt is not RFC3339")
	}
	expires, err := time.Parse(time.RFC3339, p.ExpiresAt)
	if err != nil {
		return fmt.Errorf("license: expiresAt is not RFC3339")
	}
	if !expires.After(issued) {
		return fmt.Errorf("license: expiresAt must be after issuedAt")
	}
	return nil
}

// Verify checks a licence file's signature and expiry against pub.
// It never returns an error for a bad licence: bad means Community,
// with the reason in Result. A nil/short public key means this build
// has no signing key configured.
func Verify(pub ed25519.PublicKey, data []byte, now time.Time) Result {
	if len(pub) != ed25519.PublicKeySize {
		return Result{Reason: "This build has no licence signing key configured; Community edition applies."}
	}
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return Result{Reason: "Licence file is not valid JSON."}
	}
	if err := env.Payload.validateShape(); err != nil {
		return Result{Payload: env.Payload, Reason: err.Error()}
	}
	sig, err := base64.StdEncoding.DecodeString(env.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Result{Payload: env.Payload, Reason: "Licence signature is malformed."}
	}
	msg, err := SigningBytes(env.Payload)
	if err != nil {
		return Result{Payload: env.Payload, Reason: "Licence payload cannot be encoded."}
	}
	if !ed25519.Verify(pub, msg, sig) {
		return Result{Payload: env.Payload, Reason: "Licence signature does not verify (tampered file or wrong signing key)."}
	}
	expires, _ := time.Parse(time.RFC3339, env.Payload.ExpiresAt)
	if now.After(expires) {
		return Result{Expired: true, Payload: env.Payload,
			Reason: "Licence expired on " + env.Payload.ExpiresAt + "; Community edition applies. Existing features and data are unaffected."}
	}
	return Result{Valid: true, Payload: env.Payload}
}

// EmbeddedPublicKey returns the build-time public key, if any.
func EmbeddedPublicKey() (ed25519.PublicKey, bool) {
	if strings.TrimSpace(PublicKeyBase64) == "" {
		return nil, false
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(PublicKeyBase64))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, false
	}
	return ed25519.PublicKey(b), true
}
