// Command licensegen is Smith's OFFLINE licence tool. It is not
// shipped in releases and must never run in CI with a real key.
//
//	keygen: create an Ed25519 key pair. Keep the private key offline
//	        (encrypted backup, never in git). Embed the public key in
//	        Professional builds via -ldflags -X (printed by keygen).
//	sign:   issue a signed licence file for a customer.
//
// Usage:
//
//	go run ./tools/licensegen keygen -out ~/offline/dbes-license-key
//	go run ./tools/licensegen sign -key ~/offline/dbes-license-key.private \
//	  -licensee "Acme Co" -edition professional -seats 5 \
//	  -expires 2027-12-17 -features audit-export,priority-support \
//	  -out acme-license.json
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"dbquickbrowser/internal/license"
)

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "licensegen: "+format+"\n", args...)
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		fatal("usage: licensegen keygen|sign (see package comment)")
	}
	switch os.Args[1] {
	case "keygen":
		keygen(os.Args[2:])
	case "sign":
		sign(os.Args[2:])
	default:
		fatal("unknown command %q", os.Args[1])
	}
}

func keygen(args []string) {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	out := fs.String("out", "", "output path prefix (writes <out>.private and <out>.public)")
	_ = fs.Parse(args)
	if *out == "" {
		fatal("keygen needs -out <path prefix>")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fatal("generate key: %v", err)
	}
	// O_EXCL: never silently overwrite an existing private key.
	f, err := os.OpenFile(*out+".private", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G703 -- offline operator tool: path explicitly named by Smith
	if err != nil {
		fatal("create private key file: %v", err)
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(priv) + "\n"); err != nil {
		fatal("write private key: %v", err)
	}
	if err := f.Close(); err != nil {
		fatal("close private key: %v", err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	if err := os.WriteFile(*out+".public", []byte(pubB64+"\n"), 0o644); err != nil { // #nosec G306 G703 -- public key, operator-named offline path
		fatal("write public key: %v", err)
	}
	fmt.Printf("Private key: %s.private (KEEP OFFLINE, never commit, back up encrypted)\n", *out)
	fmt.Printf("Public key:  %s\n", pubB64)
	fmt.Printf("Embed in builds: -ldflags \"-X dbquickbrowser/internal/license.PublicKeyBase64=%s\"\n", pubB64)
}

func sign(args []string) {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	keyPath := fs.String("key", "", "private key file from keygen")
	licensee := fs.String("licensee", "", "customer name")
	editionName := fs.String("edition", "professional", "professional|team")
	seats := fs.Int("seats", 1, "seat count")
	expires := fs.String("expires", "", "expiry date YYYY-MM-DD")
	features := fs.String("features", "", "comma-separated feature IDs")
	out := fs.String("out", "", "output licence file")
	_ = fs.Parse(args)
	if *keyPath == "" || *licensee == "" || *expires == "" || *out == "" {
		fatal("sign needs -key, -licensee, -expires and -out")
	}
	raw, err := os.ReadFile(*keyPath) // #nosec G304 -- operator-supplied offline path
	if err != nil {
		fatal("read private key: %v", err)
	}
	privBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(privBytes) != ed25519.PrivateKeySize {
		fatal("private key file is not a base64 Ed25519 private key")
	}
	exp, err := time.Parse("2006-01-02", *expires)
	if err != nil {
		fatal("expires must be YYYY-MM-DD: %v", err)
	}
	idBytes := make([]byte, 6)
	if _, err := rand.Read(idBytes); err != nil {
		fatal("license id: %v", err)
	}
	var feats []string
	if strings.TrimSpace(*features) != "" {
		for _, f := range strings.Split(*features, ",") {
			feats = append(feats, strings.TrimSpace(f))
		}
	}
	payload := license.Payload{
		Version:   1,
		LicenseID: "dbes-" + hex.EncodeToString(idBytes),
		Licensee:  *licensee,
		Edition:   *editionName,
		Seats:     *seats,
		IssuedAt:  time.Now().UTC().Format(time.RFC3339),
		ExpiresAt: exp.UTC().Format(time.RFC3339),
		Features:  feats,
	}
	env, err := license.Sign(ed25519.PrivateKey(privBytes), payload)
	if err != nil {
		fatal("sign: %v", err)
	}
	b, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		fatal("encode: %v", err)
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil { // #nosec G306 G703 -- licence file for the customer, operator-named offline path
		fatal("write licence: %v", err)
	}
	fmt.Printf("Wrote %s (license %s, %s, %d seats, expires %s)\n",
		*out, payload.LicenseID, payload.Edition, payload.Seats, payload.ExpiresAt)
}
