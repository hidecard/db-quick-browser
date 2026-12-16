package backup

// Studio Phase 11 vault: gzip compression, AES-256-GCM passphrase
// encryption, SHA-256 checksums, backup manifests, verification
// (checksum + integrity), restore tests into a scratch SQLite
// database, manifest comparison and retention selection.
//
// Encryption format (streaming, chunked so large backups never load
// into memory):
//
//	DBES-ENC1\n
//	{"kdf":"argon2id","time":3,"memoryKiB":65536,"threads":2,
//	 "salt":"<b64>","nonce":"<b64>","chunkSize":1048576}\n
//	[4-byte BE length][AES-256-GCM sealed chunk]...
//
// The key is Argon2id(passphrase, random salt); each chunk uses the
// random base nonce with the chunk counter XORed into its last four
// bytes, so nonces never repeat under one key. The passphrase itself
// is never stored anywhere — not in the file, manifest, catalogue or
// audit log. A wrong passphrase fails GCM authentication on the first
// chunk and the partial plaintext is removed.

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"
)

const (
	encMagic     = "DBES-ENC1\n"
	encChunkSize = 1 << 20 // 1 MiB plaintext per GCM chunk
	// Argon2id parameters (above the OWASP minimum m=19MiB,t=2,p=1).
	argonTime    = 3
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 2
	keyLen       = 32 // AES-256
)

type encHeader struct {
	KDF       string `json:"kdf"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memoryKiB"`
	Threads   uint8  `json:"threads"`
	Salt      string `json:"salt"`
	Nonce     string `json:"nonce"`
	ChunkSize int    `json:"chunkSize"`
}

// SHA256File returns the hex SHA-256 of a file, streamed.
func SHA256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// GzipFile compresses src to dst (created/truncated, 0600).
func GzipFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	gz, _ := gzip.NewWriterLevel(out, gzip.BestCompression)
	if _, err := io.Copy(gz, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := gz.Close(); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// GunzipFile decompresses src to dst (created/truncated, 0600).
// A corrupt gzip stream removes the partial output.
func GunzipFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	gz, err := gzip.NewReader(in)
	if err != nil {
		return model.NewError("invalid_backup", "Not a valid gzip backup file", err.Error(), false)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	// Cap decompressed size (gzip bomb guard): a backup larger
	// than this is rejected and the partial output removed.
	const maxDecompressed = 64 << 30 // 64 GiB
	written, err := io.Copy(out, io.LimitReader(gz, maxDecompressed+1))
	if err != nil {
		out.Close()
		_ = os.Remove(dst)
		return model.NewError("invalid_backup", "Gzip backup is corrupt", err.Error(), false)
	}
	if written > maxDecompressed {
		out.Close()
		_ = os.Remove(dst)
		return model.NewError("invalid_backup", "Decompressed backup exceeds the 64 GiB safety limit", "", false)
	}
	return out.Close()
}

func deriveKey(passphrase string, salt []byte, time, memory uint32, threads uint8) []byte {
	return argon2.IDKey([]byte(passphrase), salt, time, memory, threads, keyLen)
}

func chunkNonce(base []byte, counter uint32) []byte {
	nonce := append([]byte(nil), base...)
	v := binary.BigEndian.Uint32(nonce[len(nonce)-4:]) ^ counter
	binary.BigEndian.PutUint32(nonce[len(nonce)-4:], v)
	return nonce
}

// EncryptFile encrypts src to dst with AES-256-GCM under a key
// derived from passphrase (Argon2id, random salt/nonce per file).
func EncryptFile(src, dst, passphrase string) error {
	if len(passphrase) < 8 {
		return model.NewError("validation",
			"Encryption passphrase must be at least 8 characters", "", false)
	}
	salt := make([]byte, 16)
	baseNonce := make([]byte, 12)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	if _, err := rand.Read(baseNonce); err != nil {
		return err
	}
	key := deriveKey(passphrase, salt, argonTime, argonMemory, argonThreads)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	header := encHeader{
		KDF: "argon2id", Time: argonTime, MemoryKiB: argonMemory,
		Threads:   argonThreads,
		Salt:      base64.StdEncoding.EncodeToString(salt),
		Nonce:     base64.StdEncoding.EncodeToString(baseNonce),
		ChunkSize: encChunkSize,
	}
	headerJSON, _ := json.Marshal(header)
	if _, err := out.WriteString(encMagic + string(headerJSON) + "\n"); err != nil {
		return fail(err)
	}
	buf := make([]byte, encChunkSize)
	var counter uint32
	for {
		n, readErr := io.ReadFull(in, buf)
		if n > 0 {
			sealed := gcm.Seal(nil, chunkNonce(baseNonce, counter), buf[:n], nil)
			// sealed is at most encChunkSize+overhead (1 MiB+16),
			// far below uint32 range; check anyway for the format.
			var lenBuf [4]byte
			if len(sealed) <= math.MaxUint32 {
				binary.BigEndian.PutUint32(lenBuf[:], uint32(len(sealed))) // #nosec G115 -- bounds-checked immediately above; sealed <= 1 MiB chunk + GCM overhead
			} else {
				return fail(model.NewError("invalid_backup", "Encrypted chunk too large", "", false))
			}
			if _, err := out.Write(lenBuf[:]); err != nil {
				return fail(err)
			}
			if _, err := out.Write(sealed); err != nil {
				return fail(err)
			}
			counter++
		}
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
		if readErr != nil {
			return fail(readErr)
		}
	}
	return out.Close()
}

// IsEncrypted reports whether path carries the DBES encryption magic.
func IsEncrypted(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, len(encMagic))
	n, _ := io.ReadFull(f, buf)
	return n == len(encMagic) && string(buf) == encMagic
}

// IsGzip reports whether path starts with the gzip magic bytes.
func IsGzip(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 2)
	n, _ := io.ReadFull(f, buf)
	return n == 2 && buf[0] == 0x1f && buf[1] == 0x8b
}

// DecryptFile decrypts a DBES-ENC1 file. A wrong passphrase (or a
// tampered file) fails GCM authentication; the partial plaintext is
// removed and the error never echoes the passphrase.
func DecryptFile(src, dst, passphrase string) error {
	if passphrase == "" {
		return model.NewError("passphrase_required",
			"This backup is encrypted — enter its passphrase to continue", "", false)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	reader := bufio.NewReader(in)
	magic, err := reader.ReadString('\n')
	if err != nil || magic != encMagic {
		return model.NewError("invalid_backup",
			"Not a Database Engineering Studio encrypted backup", "", false)
	}
	headerLine, err := reader.ReadString('\n')
	if err != nil {
		return model.NewError("invalid_backup", "Encrypted backup header is truncated", "", false)
	}
	var header encHeader
	if err := json.Unmarshal([]byte(headerLine), &header); err != nil ||
		header.KDF != "argon2id" {
		return model.NewError("invalid_backup", "Encrypted backup header is not recognised", "", false)
	}
	salt, err1 := base64.StdEncoding.DecodeString(header.Salt)
	baseNonce, err2 := base64.StdEncoding.DecodeString(header.Nonce)
	if err1 != nil || err2 != nil || len(baseNonce) != 12 ||
		header.ChunkSize <= 0 || header.ChunkSize > 64<<20 ||
		header.Time == 0 || header.Time > 100 ||
		header.MemoryKiB == 0 || header.MemoryKiB > 4<<20 || header.Threads == 0 {
		return model.NewError("invalid_backup", "Encrypted backup header is corrupt", "", false)
	}
	key := deriveKey(passphrase, salt, header.Time, header.MemoryKiB, header.Threads)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	var counter uint32
	for {
		var lenBuf [4]byte
		if _, err := io.ReadFull(reader, lenBuf[:]); err != nil {
			if err == io.EOF {
				break
			}
			return fail(model.NewError("invalid_backup",
				"Encrypted backup is truncated", "", false))
		}
		size := binary.BigEndian.Uint32(lenBuf[:])
		if size == 0 || int(size) > header.ChunkSize+gcm.Overhead() {
			return fail(model.NewError("invalid_backup",
				"Encrypted backup chunk size is corrupt", "", false))
		}
		sealed := make([]byte, size)
		if _, err := io.ReadFull(reader, sealed); err != nil {
			return fail(model.NewError("invalid_backup",
				"Encrypted backup is truncated", "", false))
		}
		plain, err := gcm.Open(nil, chunkNonce(baseNonce, counter), sealed, nil)
		if err != nil {
			return fail(model.NewError("decrypt_failed",
				"Decryption failed — wrong passphrase or the file was modified", "", false))
		}
		if _, err := out.Write(plain); err != nil {
			return fail(err)
		}
		counter++
	}
	return out.Close()
}

// UnwrapToTemp decrypts (when encrypted) and decompresses (when
// gzipped) a backup into a fresh temp file, detected by magic bytes
// rather than extension. The caller must invoke cleanup. Plain
// backups are returned as-is with a no-op cleanup.
func UnwrapToTemp(path, passphrase string) (plain string, cleanup func(), err error) {
	current := path
	var temps []string
	cleanup = func() {
		for _, t := range temps {
			_ = os.Remove(t)
		}
	}
	if IsEncrypted(current) {
		tmp, terr := os.CreateTemp("", "dbes-backup-dec-*")
		if terr != nil {
			return "", cleanup, terr
		}
		tmp.Close()
		temps = append(temps, tmp.Name())
		if err := DecryptFile(current, tmp.Name(), passphrase); err != nil {
			cleanup()
			return "", func() {}, err
		}
		current = tmp.Name()
	}
	if IsGzip(current) {
		tmp, terr := os.CreateTemp("", "dbes-backup-gz-*")
		if terr != nil {
			cleanup()
			return "", func() {}, terr
		}
		tmp.Close()
		temps = append(temps, tmp.Name())
		if err := GunzipFile(current, tmp.Name()); err != nil {
			cleanup()
			return "", func() {}, err
		}
		current = tmp.Name()
	}
	return current, cleanup, nil
}

// ManifestPath is the sidecar path for a backup file.
func ManifestPath(backupPath string) string { return backupPath + ".manifest.json" }

// WriteManifest writes the sidecar manifest JSON (0600).
func WriteManifest(backupPath string, m model.BackupManifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ManifestPath(backupPath), append(data, '\n'), 0o600)
}

// ReadManifest reads the sidecar manifest for a backup file.
func ReadManifest(backupPath string) (model.BackupManifest, error) {
	data, err := os.ReadFile(ManifestPath(backupPath))
	if err != nil {
		return model.BackupManifest{}, err
	}
	var m model.BackupManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return model.BackupManifest{}, model.NewError("invalid_backup",
			"Backup manifest is not valid JSON", err.Error(), false)
	}
	return m, nil
}

func isSQLitePlain(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	header := make([]byte, 16)
	n, _ := io.ReadFull(f, header)
	return n == 16 && string(header) == "SQLite format 3\x00"
}

// sqliteCounts opens a SQLite file read-only and returns integrity
// plus per-table row counts.
func sqliteCounts(path string) (integrity string, counts []model.BackupTableCount, err error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return "", nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return "", nil, err
	}
	rows, err := db.Query(`SELECT name FROM sqlite_master
		WHERE type='table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name`)
	if err != nil {
		return integrity, nil, err
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return integrity, nil, err
		}
		names = append(names, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return integrity, nil, err
	}
	counts = []model.BackupTableCount{}
	quote := drivers.SQLite{}.QuoteIdent
	for _, name := range names {
		var n int64
		if err := db.QueryRow("SELECT COUNT(*) FROM " + quote(name)).Scan(&n); err != nil {
			return integrity, counts, err
		}
		counts = append(counts, model.BackupTableCount{Name: name, Rows: n})
	}
	return integrity, counts, nil
}

// restoreTestSQL executes a SQLite SQL dump into a scratch database
// and returns the resulting table counts.
func restoreTestSQL(dumpPath string) ([]model.BackupTableCount, error) {
	data, err := os.ReadFile(dumpPath)
	if err != nil {
		return nil, err
	}
	if len(data) > 256<<20 {
		return nil, model.NewError("invalid_backup",
			"SQL dump exceeds the 256 MB restore-test cap", "", false)
	}
	tmpDir, err := os.MkdirTemp("", "dbes-restore-test-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	dbPath := filepath.Join(tmpDir, "scratch.db")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	_, _ = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF")
	for _, span := range query.SplitStatements("sqlite", string(data)) {
		stmt := strings.TrimSpace(span.SQL)
		upper := strings.ToUpper(stmt)
		if stmt == "" || strings.HasPrefix(upper, "BEGIN") ||
			strings.HasPrefix(upper, "COMMIT") || strings.HasPrefix(upper, "VACUUM") {
			continue
		}
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			conn.Close()
			db.Close()
			return nil, fmt.Errorf("restore test statement failed: %w", err)
		}
	}
	conn.Close()
	db.Close()
	_, counts, err := sqliteCounts(dbPath)
	return counts, err
}

func countsMatch(expected, found []model.BackupTableCount) (bool, string) {
	foundMap := map[string]int64{}
	for _, c := range found {
		foundMap[strings.ToLower(c.Name)] = c.Rows
	}
	var problems []string
	for _, e := range expected {
		got, ok := foundMap[strings.ToLower(e.Name)]
		if !ok {
			problems = append(problems, "table "+e.Name+" missing")
		} else if got != e.Rows {
			problems = append(problems,
				fmt.Sprintf("table %s has %d rows, manifest says %d", e.Name, got, e.Rows))
		}
	}
	if len(problems) > 0 {
		return false, strings.Join(problems, "; ")
	}
	return true, ""
}

// VerifyOptions controls VerifyFile.
type VerifyOptions struct {
	Passphrase  string
	RestoreTest bool
}

// VerifyFile runs checksum + integrity verification of a backup file
// against its manifest (manifest may be nil for a bare file: then
// only integrity/parse checks run and the result says so). With
// RestoreTest, SQLite backups are restored into a scratch database
// and table/row counts compared to the manifest; SQL dumps for
// server drivers honestly report "not-run" (a scratch server would
// be needed) instead of claiming a test that never happened.
func VerifyFile(path string, manifest *model.BackupManifest, opts VerifyOptions) model.BackupVerifyResult {
	result := model.BackupVerifyResult{
		FilePath: path, RestoreTest: "not-run",
		Checks: []string{}, Tables: []model.BackupTableCount{},
		VerifiedAt: time.Now().UTC().Format(time.RFC3339),
	}
	passed := true
	fail := func(check string) {
		passed = false
		result.Checks = append(result.Checks, "FAIL "+check)
	}
	ok := func(check string) {
		result.Checks = append(result.Checks, "OK "+check)
	}

	info, err := os.Stat(path)
	if err != nil {
		fail("file exists: " + err.Error())
		result.Passed = false
		result.Detail = "Backup file is missing or unreadable."
		return result
	}
	_ = info

	// 1. Checksum of the file as stored.
	if manifest != nil && manifest.SHA256 != "" {
		sum, err := SHA256File(path)
		switch {
		case err != nil:
			fail("checksum: " + err.Error())
		case sum != manifest.SHA256:
			fail("checksum mismatch — file changed since backup")
		default:
			result.ChecksumOK = true
			ok("SHA-256 checksum matches manifest")
		}
	} else {
		result.Checks = append(result.Checks,
			"SKIP checksum — no manifest checksum recorded")
	}

	// 2. Unwrap (decrypt/decompress) — proves the passphrase and the
	// gzip stream, when present.
	plain, cleanup, err := UnwrapToTemp(path, opts.Passphrase)
	if err != nil {
		fail("unwrap: " + errTextOf(err))
		result.Passed = false
		result.Detail = "Could not decrypt/decompress the backup."
		return result
	}
	defer cleanup()
	if IsEncrypted(path) {
		ok("AES-256-GCM decryption authenticated")
	}
	if manifest != nil && manifest.PlainSHA256 != "" {
		sum, err := SHA256File(plain)
		if err != nil || sum != manifest.PlainSHA256 {
			fail("plain-dump checksum mismatch after unwrap")
		} else {
			ok("plain-dump SHA-256 matches manifest")
		}
	}

	// 3. Integrity / parse.
	driver := ""
	if manifest != nil {
		driver = strings.ToLower(manifest.Driver)
	}
	if isSQLitePlain(plain) {
		integrity, counts, err := sqliteCounts(plain)
		switch {
		case err != nil:
			fail("SQLite integrity_check: " + err.Error())
		case integrity != "ok":
			fail("SQLite integrity_check: " + integrity)
		default:
			result.IntegrityOK = true
			ok(fmt.Sprintf("SQLite integrity_check ok (%d tables)", len(counts)))
			result.Tables = counts
		}
		// 4. Restore test: the file itself is the restored database;
		// opening it read-only and counting rows is the test.
		if opts.RestoreTest && result.IntegrityOK {
			if manifest != nil && len(manifest.Tables) > 0 {
				if match, problem := countsMatch(manifest.Tables, result.Tables); match {
					result.RestoreTest = "pass"
					ok("restore test: tables and row counts match manifest")
				} else {
					result.RestoreTest = "fail"
					fail("restore test: " + problem)
				}
			} else {
				result.RestoreTest = "pass"
				ok("restore test: scratch open + row counts (no manifest counts to compare)")
			}
		}
	} else {
		data, err := os.ReadFile(plain)
		if err != nil {
			fail("read dump: " + err.Error())
		} else {
			dialect := driver
			if dialect == "" {
				dialect = "sqlite"
			}
			stmts := query.SplitStatements(dialect, string(data))
			if len(stmts) == 0 {
				fail("SQL parse: no statements found")
			} else {
				result.IntegrityOK = true
				ok(fmt.Sprintf("SQL dump parses (%d statements)", len(stmts)))
			}
		}
		if opts.RestoreTest && result.IntegrityOK {
			if driver == "sqlite" || driver == "" {
				counts, err := restoreTestSQL(plain)
				if err != nil {
					result.RestoreTest = "fail"
					fail("restore test: " + err.Error())
				} else {
					result.Tables = counts
					if manifest != nil && len(manifest.Tables) > 0 {
						if match, problem := countsMatch(manifest.Tables, counts); match {
							result.RestoreTest = "pass"
							ok("restore test into scratch SQLite: tables and row counts match manifest")
						} else {
							result.RestoreTest = "fail"
							fail("restore test: " + problem)
						}
					} else {
						result.RestoreTest = "pass"
						ok("restore test into scratch SQLite completed")
					}
				}
			} else {
				result.Checks = append(result.Checks,
					"SKIP restore test — "+driver+" dump needs a scratch server; checksum + parse only")
			}
		}
	}

	result.Passed = passed && result.IntegrityOK &&
		(manifest == nil || manifest.SHA256 == "" || result.ChecksumOK)
	switch {
	case !result.Passed:
		result.Detail = "Verification failed — see checks."
	case result.RestoreTest == "pass":
		result.Detail = "Checksum, integrity and restore test passed."
	case opts.RestoreTest:
		result.Detail = "Checksum and integrity passed; restore test not run for this driver."
	default:
		result.Detail = "Checksum and integrity passed (restore test not requested)."
	}
	return result
}

func errTextOf(err error) string {
	var ae *model.AppError
	if errors.As(err, &ae) {
		return ae.Message
	}
	return err.Error()
}

// CompareManifests diffs two manifests at table/row-count level.
func CompareManifests(a, b model.BackupManifest) model.BackupComparison {
	aMap := map[string]model.BackupTableCount{}
	for _, t := range a.Tables {
		aMap[strings.ToLower(t.Name)] = t
	}
	bMap := map[string]model.BackupTableCount{}
	for _, t := range b.Tables {
		bMap[strings.ToLower(t.Name)] = t
	}
	names := map[string]string{}
	for k, t := range aMap {
		names[k] = t.Name
	}
	for k, t := range bMap {
		names[k] = t.Name
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	comp := model.BackupComparison{
		AName: a.FileName, BName: b.FileName,
		Rows: []model.BackupCompareRow{},
		Note: "Manifest diff: table set and row counts only — row contents are not compared.",
	}
	for _, k := range keys {
		ta, inA := aMap[k]
		tb, inB := bMap[k]
		row := model.BackupCompareRow{Table: names[k], RowsA: ta.Rows, RowsB: tb.Rows,
			Delta: tb.Rows - ta.Rows}
		switch {
		case !inA:
			row.Change = "added"
			comp.Added++
		case !inB:
			row.Change = "removed"
			comp.Removed++
		case ta.Rows != tb.Rows:
			row.Change = "rows-changed"
			comp.Changed++
		default:
			row.Change = "same"
			comp.Same++
		}
		comp.Rows = append(comp.Rows, row)
	}
	return comp
}

// SelectRetention splits entries into keep/delete under a policy:
// an entry is kept when it is among the newest keepN (keepN > 0) OR
// younger than keepDays (keepDays > 0). Both zero keeps everything.
// The union rule is deliberate: retention never deletes a backup
// that either rule still protects.
func SelectRetention(entries []model.BackupEntry, keepN, keepDays int,
	now time.Time) (keep, del []model.BackupEntry) {
	sorted := append([]model.BackupEntry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].CreatedAt > sorted[j].CreatedAt
	})
	keep = []model.BackupEntry{}
	del = []model.BackupEntry{}
	for i, e := range sorted {
		protected := keepN <= 0 && keepDays <= 0
		if keepN > 0 && i < keepN {
			protected = true
		}
		if keepDays > 0 {
			if created, err := time.Parse(time.RFC3339, e.CreatedAt); err == nil &&
				now.Sub(created) <= time.Duration(keepDays)*24*time.Hour {
				protected = true
			}
		}
		if protected {
			keep = append(keep, e)
		} else {
			del = append(del, e)
		}
	}
	return keep, del
}
