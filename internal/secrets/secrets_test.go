package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

// fakeKeyring is an in-memory keyring; fail=true simulates no Secret
// Service daemon.
type fakeKeyring struct {
	data map[string]string
	fail bool
}

func (f *fakeKeyring) funcs() keyringFuncs {
	return keyringFuncs{
		get: func(service, user string) (string, error) {
			if f.fail {
				return "", errors.New("dbus: no secret service")
			}
			pw, ok := f.data[service+"/"+user]
			if !ok {
				return "", keyring.ErrNotFound
			}
			return pw, nil
		},
		set: func(service, user, password string) error {
			if f.fail {
				return errors.New("dbus: no secret service")
			}
			f.data[service+"/"+user] = password
			return nil
		},
		delete: func(service, user string) error {
			if f.fail {
				return errors.New("dbus: no secret service")
			}
			if _, ok := f.data[service+"/"+user]; !ok {
				return keyring.ErrNotFound
			}
			delete(f.data, service+"/"+user)
			return nil
		},
	}
}

func TestKeyringBackend(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeKeyring{data: map[string]string{}}
	store := newWithKeyring(dir, fake.funcs())

	if err := store.Set("profile-1", "s3cret"); err != nil {
		t.Fatal(err)
	}
	pw, err := store.Get("profile-1")
	if err != nil || pw != "s3cret" {
		t.Fatalf("Get = %q err=%v", pw, err)
	}
	if info := store.Info(); info.Backend != BackendKeyring || info.Warning != "" {
		t.Fatalf("Info = %+v", info)
	}
	// No fallback files should exist when the keyring works.
	if _, err := os.Stat(filepath.Join(dir, "secrets.enc.json")); !os.IsNotExist(err) {
		t.Fatal("fallback file created despite working keyring")
	}
	if _, err := store.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get missing err = %v", err)
	}
	if err := store.Delete("profile-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("profile-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after delete err = %v", err)
	}
}

func TestEncryptedFileFallback(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeKeyring{data: map[string]string{}, fail: true}
	store := newWithKeyring(dir, fake.funcs())

	if err := store.Set("profile-1", "s3cret-p@ss"); err != nil {
		t.Fatal(err)
	}
	pw, err := store.Get("profile-1")
	if err != nil || pw != "s3cret-p@ss" {
		t.Fatalf("Get = %q err=%v", pw, err)
	}
	info := store.Info()
	if info.Backend != BackendEncryptedFile || info.Warning == "" {
		t.Fatalf("Info = %+v, want encrypted-file with warning", info)
	}
	// Ciphertext on disk must not contain the plaintext; key is 0600.
	raw, err := os.ReadFile(filepath.Join(dir, "secrets.enc.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cret") {
		t.Fatal("plaintext password in fallback file")
	}
	keyInfo, err := os.Stat(filepath.Join(dir, "secrets.key"))
	if err != nil {
		t.Fatal(err)
	}
	if keyInfo.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %v, want 0600", keyInfo.Mode().Perm())
	}
	// A fresh Store over the same dir reads it back (restart).
	store2 := newWithKeyring(dir, fake.funcs())
	if pw, err := store2.Get("profile-1"); err != nil || pw != "s3cret-p@ss" {
		t.Fatalf("restart Get = %q err=%v", pw, err)
	}
	if err := store.Delete("profile-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("profile-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after delete err = %v", err)
	}
	// Deleting a missing ref is not an error.
	if err := store.Delete("never-existed"); err != nil {
		t.Fatal(err)
	}
}

func TestGetFallsBackWhenKeyringMisses(t *testing.T) {
	dir := t.TempDir()
	// Save while keyring is down...
	down := &fakeKeyring{data: map[string]string{}, fail: true}
	if err := newWithKeyring(dir, down.funcs()).Set("profile-9", "pw9"); err != nil {
		t.Fatal(err)
	}
	// ...then keyring comes back (empty): Get must still find the
	// fallback copy instead of reporting not-found.
	up := &fakeKeyring{data: map[string]string{}}
	pw, err := newWithKeyring(dir, up.funcs()).Get("profile-9")
	if err != nil || pw != "pw9" {
		t.Fatalf("Get = %q err=%v", pw, err)
	}
}
