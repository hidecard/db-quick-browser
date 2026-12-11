// Package secrets stores profile passwords. The primary backend is the
// OS keyring (Windows Credential Manager / macOS Keychain / Linux Secret
// Service via zalando/go-keyring). When the keyring is unavailable —
// common on headless Linux without a Secret Service daemon — passwords
// fall back to an AES-256-GCM encrypted file in the app config directory,
// and Info() reports that so the UI can warn the user. Passwords are
// never stored in app.db and never logged.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"dbquickbrowser/internal/model"

	"github.com/zalando/go-keyring"
)

const serviceName = "db-quick-browser"

// Backend names reported to the frontend.
const (
	BackendKeyring       = "keyring"
	BackendEncryptedFile = "encrypted-file"
)

// ErrNotFound is returned by Get when no secret exists for a ref.
var ErrNotFound = errors.New("secret not found")

// keyringFuncs is the injectable keyring surface (tests substitute fakes).
type keyringFuncs struct {
	get    func(service, user string) (string, error)
	set    func(service, user, password string) error
	delete func(service, user string) error
}

// Store is the secret store. dir is the app config directory holding the
// fallback files (secrets.key + secrets.enc.json).
type Store struct {
	dir     string
	keyring keyringFuncs

	mu      sync.Mutex
	backend string // last known backend ("" until first use/probe)
	warning string

	probeOK bool
	probeAt time.Time
}

// New creates a Store using the real OS keyring with fallback files in dir.
func New(dir string) *Store {
	return &Store{
		dir: dir,
		keyring: keyringFuncs{
			get:    keyring.Get,
			set:    keyring.Set,
			delete: keyring.Delete,
		},
	}
}

// newWithKeyring is for tests.
func newWithKeyring(dir string, kr keyringFuncs) *Store {
	return &Store{dir: dir, keyring: kr}
}

// Set stores a password under ref. Keyring first; on failure it writes
// the encrypted fallback and records backend/warning for Info().
func (s *Store) Set(ref, password string) error {
	if ref == "" {
		return fmt.Errorf("secrets: empty ref")
	}
	if err := s.keyring.set(serviceName, ref, password); err == nil {
		s.mu.Lock()
		s.backend, s.warning = BackendKeyring, ""
		s.mu.Unlock()
		return nil
	} else {
		if ferr := s.fallbackSet(ref, password); ferr != nil {
			return fmt.Errorf("keyring unavailable (%v) and encrypted fallback failed: %w", err, ferr)
		}
		s.mu.Lock()
		s.backend = BackendEncryptedFile
		s.warning = "OS keyring is unavailable, so passwords are stored in an encrypted file in the app folder."
		s.mu.Unlock()
		return nil
	}
}

// Get returns the password for ref: keyring first, then the encrypted
// fallback (a password may have been saved while the keyring was down).
func (s *Store) Get(ref string) (string, error) {
	if ref == "" {
		return "", ErrNotFound
	}
	pw, err := s.keyring.get(serviceName, ref)
	if err == nil {
		return pw, nil
	}
	if pw, ferr := s.fallbackGet(ref); ferr == nil {
		return pw, nil
	}
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return "", ErrNotFound
}

// Delete removes the secret from both backends. Missing is not an error.
func (s *Store) Delete(ref string) error {
	if ref == "" {
		return nil
	}
	_ = s.keyring.delete(serviceName, ref)
	return s.fallbackDelete(ref)
}

// Info probes the keyring (2s timeout; ErrNotFound means the keyring
// answered and is available) and reports the active backend.
func (s *Store) Info() model.SecretStoreInfo {
	s.mu.Lock()
	backend, warning := s.backend, s.warning
	s.mu.Unlock()
	if backend == BackendEncryptedFile {
		return model.SecretStoreInfo{Backend: backend, Warning: warning}
	}
	if s.probeKeyring() {
		return model.SecretStoreInfo{Backend: BackendKeyring}
	}
	return model.SecretStoreInfo{
		Backend: BackendEncryptedFile,
		Warning: "OS keyring is unavailable, so passwords are stored in an encrypted file in the app folder.",
	}
}

func (s *Store) probeKeyring() bool {
	// Cache for a minute so a hung Secret Service daemon does not leak
	// a goroutine on every Info() call.
	s.mu.Lock()
	if !s.probeAt.IsZero() && time.Since(s.probeAt) < time.Minute {
		ok := s.probeOK
		s.mu.Unlock()
		return ok
	}
	s.mu.Unlock()

	done := make(chan bool, 1)
	go func() {
		_, err := s.keyring.get(serviceName, "__dbqb_probe__")
		done <- err == nil || errors.Is(err, keyring.ErrNotFound)
	}()
	var ok bool
	select {
	case ok = <-done:
	case <-time.After(2 * time.Second):
		ok = false
	}
	s.mu.Lock()
	s.probeOK, s.probeAt = ok, time.Now()
	s.mu.Unlock()
	return ok
}

// --- Encrypted-file fallback ---
//
// secrets.key: 32 random bytes, mode 0600, created on first use.
// secrets.enc.json: {ref: base64(nonce || AES-256-GCM ciphertext)}.
// This protects against casual disclosure (backups, shared folders), not
// against an attacker who can read both files — hence the UI warning.

func (s *Store) keyPath() string  { return filepath.Join(s.dir, "secrets.key") }
func (s *Store) dataPath() string { return filepath.Join(s.dir, "secrets.enc.json") }

func (s *Store) loadKey(create bool) ([]byte, error) {
	key, err := os.ReadFile(s.keyPath())
	if err == nil {
		if len(key) != 32 {
			return nil, fmt.Errorf("secrets: key file is corrupt")
		}
		return key, nil
	}
	if !create {
		return nil, ErrNotFound
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	key = make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(s.keyPath(), key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func (s *Store) loadData() (map[string]string, error) {
	raw, err := os.ReadFile(s.dataPath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	data := map[string]string{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("secrets: fallback file is corrupt: %w", err)
	}
	return data, nil
}

func (s *Store) saveData(data map[string]string) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	tmp := s.dataPath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.dataPath())
}

func (s *Store) gcm(create bool) (cipher.AEAD, error) {
	key, err := s.loadKey(create)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *Store) fallbackSet(ref, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gcm, err := s.gcm(true)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	// ref as additional data binds the ciphertext to its profile.
	sealed := gcm.Seal(nonce, nonce, []byte(password), []byte(ref))
	data, err := s.loadData()
	if err != nil {
		return err
	}
	data[ref] = base64.StdEncoding.EncodeToString(sealed)
	return s.saveData(data)
}

func (s *Store) fallbackGet(ref string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.loadData()
	if err != nil {
		return "", err
	}
	encoded, ok := data[ref]
	if !ok {
		return "", ErrNotFound
	}
	sealed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("secrets: fallback entry is corrupt")
	}
	gcm, err := s.gcm(false)
	if err != nil {
		return "", err
	}
	if len(sealed) < gcm.NonceSize() {
		return "", fmt.Errorf("secrets: fallback entry is corrupt")
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], []byte(ref))
	if err != nil {
		return "", fmt.Errorf("secrets: fallback entry cannot be decrypted")
	}
	return string(plain), nil
}

func (s *Store) fallbackDelete(ref string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.loadData()
	if err != nil {
		return err
	}
	if _, ok := data[ref]; !ok {
		return nil
	}
	delete(data, ref)
	return s.saveData(data)
}
