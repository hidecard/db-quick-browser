package nosql

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestParseRedisDBAndOptions(t *testing.T) {
	for input, want := range map[string]int{"": 0, "0": 0, "3": 3} {
		got, err := ParseRedisDB(input)
		if err != nil || got != want {
			t.Fatalf("ParseRedisDB(%q) = %d %v", input, got, err)
		}
	}
	for _, input := range []string{"abc", "-1", "99999"} {
		if _, err := ParseRedisDB(input); err == nil {
			t.Fatalf("ParseRedisDB(%q) accepted", input)
		}
	}
	opts, err := redisOptions(model.Profile{
		Driver: "redis", Host: "cache.example.com", Database: "2",
		Username: "app", TLSMode: "required",
	}, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if opts.Addr != "cache.example.com:6379" || opts.DB != 2 ||
		opts.TLSConfig == nil || opts.TLSConfig.ServerName != "cache.example.com" {
		t.Fatalf("opts = %+v", opts)
	}
	opts, err = redisOptions(model.Profile{Driver: "redis", TLSMode: "preferred"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if opts.Addr != "127.0.0.1:6379" || opts.TLSConfig != nil {
		t.Fatalf("preferred opts addr=%s tls=%v", opts.Addr, opts.TLSConfig)
	}
	if _, err := redisOptions(model.Profile{TLSMode: "bogus"}, ""); err == nil {
		t.Fatal("bogus TLS mode accepted")
	}
}

func TestRedisValueShaping(t *testing.T) {
	if got := clampScanCount(0); got != 100 {
		t.Fatalf("clampScanCount(0) = %d", got)
	}
	if got := clampScanCount(5000); got != 1000 {
		t.Fatalf("clampScanCount(5000) = %d", got)
	}
	if got := ttlSeconds(-2*time.Second, nil); got != -2 {
		t.Fatalf("ttl missing = %d", got)
	}
	if got := ttlSeconds(-1*time.Second, nil); got != -1 {
		t.Fatalf("ttl no-expiry = %d", got)
	}
	if got := ttlSeconds(90*time.Second, nil); got != 90 {
		t.Fatalf("ttl = %d", got)
	}
	value, truncated := capRedisString("hello", 5)
	if value != "hello" || truncated {
		t.Fatalf("capRedisString small = %q %v", value, truncated)
	}
	value, truncated = capRedisString(strings.Repeat("x", 100), 5000)
	if !truncated || !strings.HasSuffix(value, "…") {
		t.Fatalf("capRedisString truncated = %v %q", truncated, value[len(value)-4:])
	}
	entries := make([]model.RedisEntry, 0, 300)
	for i := 299; i >= 0; i-- {
		entries = append(entries, model.RedisEntry{
			Field: fmt.Sprintf("f%03d", i), Value: "v",
		})
	}
	capped, truncated := capEntries(entries, 300)
	if len(capped) != redisEntryCap || !truncated || capped[0].Field != "f000" {
		t.Fatalf("capEntries len=%d truncated=%v first=%s",
			len(capped), truncated, capped[0].Field)
	}
	if got := parseRedisInfoVersion("# Server\r\nredis_version:7.2.4\r\n"); got != "Redis 7.2.4" {
		t.Fatalf("info version = %q", got)
	}
}

func TestMongoJSONParsing(t *testing.T) {
	doc, err := ParseMongoJSON(`{"name":"Aye","n":{"$numberInt":"3"}}`, "Filter", true)
	if err != nil || doc["name"] != "Aye" {
		t.Fatalf("doc = %+v err=%v", doc, err)
	}
	empty, err := ParseMongoJSON("", "Filter", true)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty filter = %+v err=%v", empty, err)
	}
	if _, err := ParseMongoJSON("", "Document", false); err == nil {
		t.Fatal("empty document accepted")
	}
	if _, err := ParseMongoJSON(`{"broken"`, "Document", false); err == nil {
		t.Fatal("broken JSON accepted")
	}
	if _, err := ParseMongoJSON(`[1,2]`, "Document", false); err == nil {
		t.Fatal("array document accepted")
	}
	id, err := ParseMongoID(`{"$oid":"507f1f77bcf86cd799439011"}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := id.(bson.ObjectID); !ok {
		t.Fatalf("oid parsed as %T", id)
	}
	id, err = ParseMongoID(`"abc"`)
	if err != nil || id != "abc" {
		t.Fatalf("string id = %v %v", id, err)
	}
	if _, err := ParseMongoID("null"); err == nil {
		t.Fatal("null id accepted")
	}
	if got := clampMongoLimit(0); got != 50 {
		t.Fatalf("clampMongoLimit(0) = %d", got)
	}
	if got := clampMongoLimit(9999); got != 200 {
		t.Fatalf("clampMongoLimit(9999) = %d", got)
	}
	update := mongoUpdateDoc(bson.M{"_id": "x", "name": "Bo"})
	set, ok := update["$set"].(bson.M)
	if !ok || set["name"] != "Bo" {
		t.Fatalf("update = %+v", update)
	}
	if _, hasID := set["_id"]; hasID {
		t.Fatal("$set contains _id")
	}
	operator := mongoUpdateDoc(bson.M{"$inc": bson.M{"n": 1}})
	if _, ok := operator["$inc"]; !ok {
		t.Fatalf("operator update = %+v", operator)
	}
	if got := MongoDatabaseName(model.Profile{}); got != "admin" {
		t.Fatalf("default database = %s", got)
	}
	opts, err := mongoClientOptions(model.Profile{
		Driver: "mongodb", Host: "mongo.example.com", Database: "shop",
		Username: "app", TLSMode: "required",
	}, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.Hosts) != 1 || opts.Hosts[0] != "mongo.example.com:27017" ||
		opts.Auth == nil || opts.Auth.AuthSource != "shop" || opts.TLSConfig == nil {
		t.Fatalf("mongo opts hosts=%v auth=%+v", opts.Hosts, opts.Auth)
	}
}

// Live Redis test: DBQB_TEST_REDIS_ADDR=127.0.0.1:6379
// (optional DBQB_TEST_REDIS_PASS / DBQB_TEST_REDIS_DB).
func TestLiveRedis(t *testing.T) {
	addr := os.Getenv("DBQB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("DBQB_TEST_REDIS_ADDR not set")
	}
	host, portText, found := strings.Cut(addr, ":")
	port := 6379
	if found {
		fmt.Sscan(portText, &port)
	}
	profile := model.Profile{
		Driver: "redis", Host: host, Port: port,
		Database: os.Getenv("DBQB_TEST_REDIS_DB"), TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
	secret := os.Getenv("DBQB_TEST_REDIS_PASS")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := RedisPing(ctx, profile, secret); err != nil {
		t.Fatalf("ping: %v", err)
	}
	key := "dbqb:test:phase9b"
	if _, err := RedisSetString(ctx, profile, secret, key, "hello"); err != nil {
		t.Fatalf("set: %v", err)
	}
	defer RedisDeleteKey(context.Background(), profile, secret, key)
	scan, err := RedisScan(ctx, profile, secret, "dbqb:test:*", 0, 100)
	if err != nil || len(scan.Keys) == 0 {
		t.Fatalf("scan = %+v err=%v", scan, err)
	}
	detail, err := RedisGetKey(ctx, profile, secret, key)
	if err != nil || detail.Value != "hello" || detail.Type != "string" {
		t.Fatalf("detail = %+v err=%v", detail, err)
	}
	if _, err := RedisSetTTL(ctx, profile, secret, key, 60); err != nil {
		t.Fatalf("ttl: %v", err)
	}
	detail, err = RedisGetKey(ctx, profile, secret, key)
	if err != nil || detail.TTLSeconds <= 0 || detail.TTLSeconds > 60 {
		t.Fatalf("detail after ttl = %+v err=%v", detail, err)
	}
}

// Live MongoDB test: DBQB_TEST_MONGO_URI is only used to derive
// host/port/db/user/pass for a throwaway database, in the form
// mongodb://user:pass@host:port/dbname
func TestLiveMongo(t *testing.T) {
	uri := os.Getenv("DBQB_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("DBQB_TEST_MONGO_URI not set")
	}
	profile, secret := parseTestMongoURI(t, uri)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := MongoPing(ctx, profile, secret); err != nil {
		t.Fatalf("ping: %v", err)
	}
	collection := "dbqb_phase9b_test"
	inserted, err := MongoInsertDocument(ctx, profile, secret, collection,
		`{"name":"Aye","n":1}`)
	if err != nil || inserted.InsertedID == "" {
		t.Fatalf("insert = %+v err=%v", inserted, err)
	}
	defer MongoDeleteDocument(context.Background(), profile, secret,
		collection, inserted.InsertedID)
	collections, err := MongoListCollections(ctx, profile, secret)
	if err != nil || len(collections) == 0 {
		t.Fatalf("collections = %+v err=%v", collections, err)
	}
	found, err := MongoFind(ctx, profile, secret, collection, `{"name":"Aye"}`, 10)
	if err != nil || len(found.Documents) != 1 || found.Count < 1 {
		t.Fatalf("find = %+v err=%v", found, err)
	}
	updated, err := MongoUpdateDocument(ctx, profile, secret, collection,
		inserted.InsertedID, `{"name":"Bo"}`)
	if err != nil || updated.Affected != 1 {
		t.Fatalf("update = %+v err=%v", updated, err)
	}
}

func parseTestMongoURI(t *testing.T, uri string) (model.Profile, string) {
	t.Helper()
	rest := strings.TrimPrefix(uri, "mongodb://")
	rest = strings.TrimPrefix(rest, "mongodb+srv://")
	profile := model.Profile{
		Driver: "mongodb", Host: "127.0.0.1", Port: 27017,
		Database: "dbqb_test", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
	secret := ""
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		userinfo := rest[:at]
		rest = rest[at+1:]
		if user, pass, found := strings.Cut(userinfo, ":"); found {
			profile.Username, secret = user, pass
		} else {
			profile.Username = userinfo
		}
	}
	if slash := strings.Index(rest, "/"); slash >= 0 {
		if db := rest[slash+1:]; db != "" {
			if q := strings.Index(db, "?"); q >= 0 {
				db = db[:q]
			}
			profile.Database = db
		}
		rest = rest[:slash]
	}
	if host, portText, found := strings.Cut(rest, ":"); found {
		profile.Host = host
		fmt.Sscan(portText, &profile.Port)
	} else if rest != "" {
		profile.Host = rest
	}
	return profile, secret
}
