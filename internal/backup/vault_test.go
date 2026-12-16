package backup

// Studio Phase 11 vault tests: AES-256-GCM encrypt/decrypt (wrong
// passphrase refused, plaintext removed), gzip, manifest verify +
// restore test on real SQLite, tamper detection, manifest compare
// and retention selection.

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func makeSQLiteDB(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`INSERT INTO users (name) VALUES ('Aung'), ('May'), ('Thiri')`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER REFERENCES users(id), total REAL)`,
		`INSERT INTO orders (user_id, total) VALUES (1, 10.5), (2, 20)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEncryptDecryptRoundtripAndWrongPassphrase(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "dump.sql")
	content := strings.Repeat("INSERT INTO users VALUES (1,'Aung');\n", 5000)
	if err := os.WriteFile(plain, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	enc := plain + ".enc"
	if err := EncryptFile(plain, enc, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(enc) {
		t.Fatal("encrypted file not detected")
	}
	raw, _ := os.ReadFile(enc)
	if strings.Contains(string(raw), "Aung") {
		t.Fatal("plaintext leaked into encrypted file")
	}
	// Short passphrase refused at encrypt time.
	if err := EncryptFile(plain, enc+".x", "short"); err == nil {
		t.Fatal("short passphrase accepted")
	}
	// Wrong passphrase: error, and no partial plaintext left behind.
	out := filepath.Join(dir, "out.sql")
	if err := DecryptFile(enc, out, "wrong passphrase here"); err == nil {
		t.Fatal("wrong passphrase decrypted")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("partial plaintext left after failed decrypt")
	}
	// Empty passphrase: explicit passphrase_required.
	if err := DecryptFile(enc, out, ""); err == nil ||
		!strings.Contains(err.Error(), "passphrase") {
		t.Fatalf("empty passphrase err = %v", err)
	}
	if err := DecryptFile(enc, out, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	if string(got) != content {
		t.Fatal("roundtrip content mismatch")
	}
	// Tampered ciphertext fails authentication.
	raw[len(raw)-1] ^= 0xff
	tampered := enc + ".tampered"
	if err := os.WriteFile(tampered, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := DecryptFile(tampered, out, "correct horse battery"); err == nil {
		t.Fatal("tampered file decrypted")
	}
}

func TestGzipRoundtrip(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "a.sql")
	if err := os.WriteFile(plain, []byte(strings.Repeat("x", 100000)), 0o600); err != nil {
		t.Fatal(err)
	}
	gz := plain + ".gz"
	if err := GzipFile(plain, gz); err != nil {
		t.Fatal(err)
	}
	if !IsGzip(gz) {
		t.Fatal("gzip not detected")
	}
	out := filepath.Join(dir, "b.sql")
	if err := GunzipFile(gz, out); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(plain)
	b, _ := os.ReadFile(out)
	if string(a) != string(b) {
		t.Fatal("gzip roundtrip mismatch")
	}
}

func TestVerifyAndRestoreTestSQLiteFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.db")
	makeSQLiteDB(t, src)
	// Simulate a catalogue backup: gzip + encrypt the file copy.
	gz := filepath.Join(dir, "backup.db.gz")
	if err := GzipFile(src, gz); err != nil {
		t.Fatal(err)
	}
	enc := gz + ".enc"
	if err := EncryptFile(gz, enc, "backup passphrase 1"); err != nil {
		t.Fatal(err)
	}
	plainSHA, _ := SHA256File(src)
	finalSHA, _ := SHA256File(enc)
	info, _ := os.Stat(enc)
	manifest := model.BackupManifest{
		Format: "dbes-backup-manifest", Version: 1, Driver: "sqlite",
		Scope: "full", Kind: "sqlite-file", FileName: filepath.Base(enc),
		Bytes: info.Size(), SHA256: finalSHA, PlainSHA256: plainSHA,
		Compressed: true, Encrypted: true,
		Tables: []model.BackupTableCount{
			{Name: "orders", Rows: 2}, {Name: "users", Rows: 3},
		},
		TotalRows: 5,
	}
	if err := WriteManifest(enc, manifest); err != nil {
		t.Fatal(err)
	}
	readBack, err := ReadManifest(enc)
	if err != nil || readBack.SHA256 != finalSHA {
		t.Fatalf("manifest roundtrip = %+v err=%v", readBack, err)
	}

	result := VerifyFile(enc, &manifest, VerifyOptions{
		Passphrase: "backup passphrase 1", RestoreTest: true,
	})
	if !result.Passed || !result.ChecksumOK || !result.IntegrityOK ||
		result.RestoreTest != "pass" {
		t.Fatalf("verify = %+v", result)
	}
	if len(result.Tables) != 2 {
		t.Fatalf("restore-test tables = %+v", result.Tables)
	}

	// Wrong passphrase fails verification honestly.
	bad := VerifyFile(enc, &manifest, VerifyOptions{Passphrase: "nope nope nope"})
	if bad.Passed {
		t.Fatalf("wrong-passphrase verify passed: %+v", bad)
	}

	// Tampered file fails the checksum.
	raw, _ := os.ReadFile(enc)
	raw[len(raw)/2] ^= 0xff
	if err := os.WriteFile(enc, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	tampered := VerifyFile(enc, &manifest, VerifyOptions{Passphrase: "backup passphrase 1"})
	if tampered.Passed || tampered.ChecksumOK {
		t.Fatalf("tampered verify = %+v", tampered)
	}
}

func TestVerifyRestoreTestSQLiteSQLDump(t *testing.T) {
	dir := t.TempDir()
	dump := filepath.Join(dir, "users.sql")
	sqlText := "PRAGMA foreign_keys=OFF;\n" +
		"DROP TABLE IF EXISTS \"users\";\n" +
		"CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);\n" +
		"INSERT INTO users (id, name) VALUES (1,'Aung'),(2,'May');\n"
	if err := os.WriteFile(dump, []byte(sqlText), 0o600); err != nil {
		t.Fatal(err)
	}
	sum, _ := SHA256File(dump)
	manifest := model.BackupManifest{
		Driver: "sqlite", Scope: "table", Table: "users", Kind: "sql",
		FileName: "users.sql", SHA256: sum, PlainSHA256: sum,
		Tables: []model.BackupTableCount{{Name: "users", Rows: 2}},
	}
	result := VerifyFile(dump, &manifest, VerifyOptions{RestoreTest: true})
	if !result.Passed || result.RestoreTest != "pass" {
		t.Fatalf("sql restore test = %+v", result)
	}
	// Manifest row-count mismatch fails the restore test.
	manifest.Tables[0].Rows = 99
	mismatch := VerifyFile(dump, &manifest, VerifyOptions{RestoreTest: true})
	if mismatch.Passed || mismatch.RestoreTest != "fail" {
		t.Fatalf("mismatch restore test = %+v", mismatch)
	}
	// Server-driver dump: restore test honestly not-run.
	manifest.Driver = "postgres"
	manifest.Tables[0].Rows = 2
	server := VerifyFile(dump, &manifest, VerifyOptions{RestoreTest: true})
	if server.RestoreTest != "not-run" || !server.Passed {
		t.Fatalf("server verify = %+v", server)
	}
}

func TestCompareManifestsAndRetention(t *testing.T) {
	a := model.BackupManifest{FileName: "a.db", Tables: []model.BackupTableCount{
		{Name: "users", Rows: 3}, {Name: "orders", Rows: 2}, {Name: "old", Rows: 1},
	}}
	b := model.BackupManifest{FileName: "b.db", Tables: []model.BackupTableCount{
		{Name: "users", Rows: 5}, {Name: "orders", Rows: 2}, {Name: "new", Rows: 7},
	}}
	comp := CompareManifests(a, b)
	if comp.Added != 1 || comp.Removed != 1 || comp.Changed != 1 || comp.Same != 1 {
		t.Fatalf("compare = %+v", comp)
	}

	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	mk := func(daysAgo int) model.BackupEntry {
		return model.BackupEntry{
			CreatedAt: now.Add(-time.Duration(daysAgo) * 24 * time.Hour).Format(time.RFC3339),
		}
	}
	entries := []model.BackupEntry{mk(0), mk(1), mk(5), mk(10), mk(40)}
	// keepN=2 alone: newest two kept.
	keep, del := SelectRetention(entries, 2, 0, now)
	if len(keep) != 2 || len(del) != 3 {
		t.Fatalf("keepN retention keep=%d del=%d", len(keep), len(del))
	}
	// keepDays=7 alone: 0,1,5 days kept.
	keep, del = SelectRetention(entries, 0, 7, now)
	if len(keep) != 3 || len(del) != 2 {
		t.Fatalf("keepDays retention keep=%d del=%d", len(keep), len(del))
	}
	// Union: keepN=1 OR keepDays=7 → 3 kept (age rule protects more).
	keep, _ = SelectRetention(entries, 1, 7, now)
	if len(keep) != 3 {
		t.Fatalf("union retention keep=%d", len(keep))
	}
	// Both zero: keep everything.
	keep, del = SelectRetention(entries, 0, 0, now)
	if len(keep) != 5 || len(del) != 0 {
		t.Fatalf("no-policy retention keep=%d del=%d", len(keep), len(del))
	}
}
