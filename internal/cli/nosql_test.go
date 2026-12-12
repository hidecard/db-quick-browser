package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/nosql"
	"dbquickbrowser/internal/secrets"
	"dbquickbrowser/internal/storage"
)

func TestRedisDetailExportShaping(t *testing.T) {
	hash := redisDetailExport(model.RedisKeyDetail{
		Key: "user:1", Type: "hash", Exists: true, TTLSeconds: -1, Size: 2,
		Entries: []model.RedisEntry{
			{Field: "name", Value: "Arkar"}, {Field: "city", Value: "Yangon"},
		},
	})
	obj, ok := hash["value"].(map[string]string)
	if !ok || obj["name"] != "Arkar" || obj["city"] != "Yangon" {
		t.Fatalf("hash value = %#v", hash["value"])
	}
	list := redisDetailExport(model.RedisKeyDetail{
		Key: "q", Type: "list", Exists: true, Size: 2,
		Entries: []model.RedisEntry{{Value: "a"}, {Value: "b"}},
	})
	if values, ok := list["value"].([]string); !ok || len(values) != 2 || values[1] != "b" {
		t.Fatalf("list value = %#v", list["value"])
	}
	zset := redisDetailExport(model.RedisKeyDetail{
		Key: "lb", Type: "zset", Exists: true, Size: 1,
		Entries: []model.RedisEntry{{Field: "low", Value: "low", Score: 1.5}},
	})
	members, ok := zset["value"].([]map[string]any)
	if !ok || members[0]["member"] != "low" || members[0]["score"] != 1.5 {
		t.Fatalf("zset value = %#v", zset["value"])
	}
	str := redisDetailExport(model.RedisKeyDetail{
		Key: "s", Type: "string", Exists: true, Value: "hello", Size: 5,
	})
	if str["value"] != "hello" || str["truncated"] != false {
		t.Fatalf("string export = %#v", str)
	}
	missing := redisDetailExport(model.RedisKeyDetail{
		Key: "gone", Type: "none", Exists: false, TTLSeconds: -2, Size: -1,
		Note: "Key does not exist (it may have expired)",
	})
	if _, hasValue := missing["value"]; hasValue || missing["exists"] != false {
		t.Fatalf("missing export = %#v", missing)
	}
	// Whole thing must JSON-marshal.
	if _, err := json.Marshal(hash); err != nil {
		t.Fatal(err)
	}
}

func TestMongoExportTextShaping(t *testing.T) {
	result := model.MongoFindResult{
		Collection: "events",
		Documents:  []string{`{"_id":{"$oid":"abc"},"level":"error"}`, `{"n":2}`},
		Count:      2, Limit: 50,
	}
	ndjson, err := mongoExportText(result, "ndjson")
	if err != nil || ndjson != result.Documents[0]+"\n"+result.Documents[1]+"\n" {
		t.Fatalf("ndjson = %q err=%v", ndjson, err)
	}
	jsonText, err := mongoExportText(result, "json")
	if err != nil {
		t.Fatal(err)
	}
	var docs []map[string]any
	if err := json.Unmarshal([]byte(jsonText), &docs); err != nil {
		t.Fatalf("json export not an array of docs: %v\n%s", err, jsonText)
	}
	if len(docs) != 2 || docs[0]["level"] != "error" {
		t.Fatalf("docs = %#v", docs)
	}
	if _, err := mongoExportText(result, "csv"); err == nil {
		t.Fatal("csv export accepted")
	}
	empty, err := mongoExportText(model.MongoFindResult{Documents: []string{}}, "json")
	if err != nil || strings.TrimSpace(empty) != "[]" {
		t.Fatalf("empty json = %q err=%v", empty, err)
	}
}

func TestNoSQLCLIGuardsAndHelp(t *testing.T) {
	f := setup(t)
	// Wrong driver: guard refusal (exit 3), no connection attempted.
	for _, args := range [][]string{
		{"redis", "get", "--profile", "shop", "somekey"},
		{"redis", "scan", "--profile", "shop"},
		{"mongo", "find", "--profile", "shop", "--collection", "users"},
		{"mongo", "export", "--profile", "cache", "--collection", "users"},
	} {
		code, _, errOut := f.run(t, args...)
		if code != 3 {
			t.Errorf("%v code=%d err=%s, want guard 3", args, code, errOut)
		}
	}
	// No mutation verbs exist.
	for _, args := range [][]string{
		{"redis", "delete", "--profile", "cache", "k"},
		{"redis", "set", "--profile", "cache", "k", "v"},
		{"mongo", "delete", "--profile", "cache", "--collection", "c"},
		{"mongo", "insert", "--profile", "cache", "--collection", "c"},
	} {
		code, _, errOut := f.run(t, args...)
		if code != 2 || !strings.Contains(errOut, "read-only") {
			t.Errorf("%v code=%d err=%s, want usage 2 read-only", args, code, errOut)
		}
	}
	// Usage errors.
	for _, args := range [][]string{
		{"redis", "get", "--profile", "cache"},
		{"redis", "scan", "--profile", "cache", "--limit", "-1"},
		{"redis", "export", "--profile", "cache", "--format", "csv"},
		{"mongo", "find", "--profile", "cache"},
		{"mongo", "find", "--profile", "cache", "--collection", "c", "--filter", "{bad"},
		{"mongo", "export", "--profile", "cache", "--collection", "c", "--format", "table"},
	} {
		if code, _, _ := f.run(t, args...); code != 2 {
			t.Errorf("%v code=%d, want usage 2", args, code)
		}
	}
	// Help text covers both commands.
	for _, cmd := range []string{"redis", "mongo"} {
		code, out, _ := f.run(t, "help", cmd)
		if code != 0 || !strings.Contains(out, "dbqb "+cmd) ||
			!strings.Contains(out, "read-only") {
			t.Errorf("help %s code=%d out=%s", cmd, code, out)
		}
	}
	code, out, _ := f.run(t, "help")
	if code != 0 || !strings.Contains(out, "redis get|scan|export") ||
		!strings.Contains(out, "mongo find|export") {
		t.Fatalf("main help code=%d\n%s", code, out)
	}
}

// --- env-gated live tests (same env pattern as internal/app) ---
//
//	DBQB_TEST_REDIS_ADDR=127.0.0.1:6379 [DBQB_TEST_REDIS_PASS=.. DBQB_TEST_REDIS_USER=.. DBQB_TEST_REDIS_DB=0]
//	DBQB_TEST_MONGO_ADDR=127.0.0.1:27017 [DBQB_TEST_MONGO_USER=.. DBQB_TEST_MONGO_PASS=.. DBQB_TEST_MONGO_DB=dbqb_test]

func liveNoSQLFixture(t *testing.T, profile model.Profile, secret string) fixture {
	t.Helper()
	dataDir := filepath.Join(t.TempDir(), "data")
	store, err := storage.Open(filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// Store the password exactly like the desktop app: secrets
	// store + reference in app.db, never plaintext.
	if secret != "" {
		profile.SecretRef = "profile-live-cli-test"
		if err := secrets.New(dataDir).Set(profile.SecretRef, secret); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = secrets.New(dataDir).Delete(profile.SecretRef) })
	}
	if _, err := store.SaveProfile(profile); err != nil {
		t.Fatal(err)
	}
	return fixture{dataDir: dataDir}
}

func splitAddr(t *testing.T, addr string, defPort int) (string, int) {
	t.Helper()
	host, portText, _ := strings.Cut(addr, ":")
	port, _ := strconv.Atoi(portText)
	if port == 0 {
		port = defPort
	}
	return host, port
}

func TestLiveRedisCLI(t *testing.T) {
	addr := os.Getenv("DBQB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("DBQB_TEST_REDIS_ADDR not set")
	}
	host, port := splitAddr(t, addr, 6379)
	profile := model.Profile{
		Name: "live-cache", Driver: "redis", Host: host, Port: port,
		Username: os.Getenv("DBQB_TEST_REDIS_USER"),
		Database: os.Getenv("DBQB_TEST_REDIS_DB"), ReadOnly: true,
		TLSMode: "disable", ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
	secret := os.Getenv("DBQB_TEST_REDIS_PASS")
	f := liveNoSQLFixture(t, profile, secret)
	// Seed via nosql directly (CLI itself has no write verb);
	// read-only profile still reads through the CLI.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	key := "dbqb:cli:str"
	if _, err := nosql.RedisSetString(ctx, profile, secret, key, "hello-cli"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = nosql.RedisDeleteKey(ctx, profile, secret, key) })
	code, out, errOut := f.run(t, "redis", "get", "--profile", "live-cache", key)
	if code != 0 || !strings.Contains(out, "hello-cli") {
		t.Fatalf("redis get code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, _ = f.run(t, "redis", "scan", "--profile", "live-cache",
		"--pattern", "dbqb:cli:*", "--format", "json")
	if code != 0 || !strings.Contains(out, key) {
		t.Fatalf("redis scan code=%d out=%s", code, out)
	}
	code, out, _ = f.run(t, "redis", "export", "--profile", "live-cache",
		"--pattern", "dbqb:cli:*")
	if code != 0 || !strings.Contains(out, "hello-cli") {
		t.Fatalf("redis export code=%d out=%s", code, out)
	}
}

func TestLiveMongoCLI(t *testing.T) {
	addr := os.Getenv("DBQB_TEST_MONGO_ADDR")
	if addr == "" {
		t.Skip("DBQB_TEST_MONGO_ADDR not set")
	}
	host, port := splitAddr(t, addr, 27017)
	db := os.Getenv("DBQB_TEST_MONGO_DB")
	if db == "" {
		db = "dbqb_test"
	}
	profile := model.Profile{
		Name: "live-logs", Driver: "mongodb", Host: host, Port: port,
		Username: os.Getenv("DBQB_TEST_MONGO_USER"), Database: db,
		ReadOnly: true, TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
	secret := os.Getenv("DBQB_TEST_MONGO_PASS")
	f := liveNoSQLFixture(t, profile, secret)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	collection := "dbqb_cli_events"
	inserted, err := nosql.MongoInsertDocument(ctx, profile, secret, collection,
		`{"level":"error","msg":"cli-live"}`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = nosql.MongoDeleteDocument(ctx, profile, secret, collection, inserted.InsertedID)
	})
	code, out, errOut := f.run(t, "mongo", "find", "--profile", "live-logs",
		"--collection", collection, "--filter", `{"msg":"cli-live"}`,
		"--format", "json")
	if code != 0 || !strings.Contains(out, "cli-live") {
		t.Fatalf("mongo find code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, _ = f.run(t, "mongo", "export", "--profile", "live-logs",
		"--collection", collection, "--filter", `{"msg":"cli-live"}`,
		"--format", "ndjson")
	if code != 0 || !strings.Contains(out, "cli-live") {
		t.Fatalf("mongo export code=%d out=%s", code, out)
	}
}
