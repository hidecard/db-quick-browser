package license

import (
	"crypto/ed25519"
	"encoding/json"
	"testing"
	"time"
)

// TEST KEYS ONLY: generated fresh in each test run. No real signing
// key exists in this repo, and none ever should.
func testPayload() Payload {
	return Payload{
		Version: 1, LicenseID: "test-0001", Licensee: "Test Licensee (test key)",
		Edition: "professional", Seats: 5,
		IssuedAt: "2026-12-17T00:00:00Z", ExpiresAt: "2027-12-17T00:00:00Z",
		Features: []string{"audit-export", "priority-support"},
	}
}

func signed(t *testing.T, priv ed25519.PrivateKey, p Payload) []byte {
	t.Helper()
	env, err := Sign(priv, p)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVerifyValid(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	res := Verify(pub, signed(t, priv, testPayload()), now)
	if !res.Valid || res.Expired {
		t.Fatalf("valid licence rejected: %+v", res)
	}
	if res.Payload.Seats != 5 || res.Payload.Edition != "professional" {
		t.Fatalf("payload mismatch: %+v", res.Payload)
	}
}

func TestVerifyExpiredFallsBack(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	now := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	res := Verify(pub, signed(t, priv, testPayload()), now)
	if res.Valid || !res.Expired {
		t.Fatalf("expired licence must be invalid+expired: %+v", res)
	}
}

func TestVerifyTampered(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	data := signed(t, priv, testPayload())
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	env.Payload.Seats = 500 // tamper after signing
	b, _ := json.Marshal(env)
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if res := Verify(pub, b, now); res.Valid {
		t.Fatal("tampered licence verified")
	}
}

func TestVerifyWrongKeyAndMalformed(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	otherPub, _, _ := ed25519.GenerateKey(nil)
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if res := Verify(otherPub, signed(t, priv, testPayload()), now); res.Valid {
		t.Fatal("licence verified under wrong key")
	}
	if res := Verify(otherPub, []byte("not json"), now); res.Valid {
		t.Fatal("malformed licence verified")
	}
	if res := Verify(nil, signed(t, priv, testPayload()), now); res.Valid {
		t.Fatal("licence verified with no public key configured")
	}
}

func TestSignRejectsBadShape(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	p := testPayload()
	p.Edition = "community" // community needs no licence; never sign one
	if _, err := Sign(priv, p); err == nil {
		t.Fatal("signing a community licence must fail")
	}
	p = testPayload()
	p.Seats = 0
	if _, err := Sign(priv, p); err == nil {
		t.Fatal("signing zero seats must fail")
	}
}
