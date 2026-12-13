package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestSaveNoSQLAndSQLServerProfiles(t *testing.T) {
	a := testApp(t)
	redisProfile, err := a.SaveProfile(model.Profile{
		Name: "cache", Driver: "redis", Host: "127.0.0.1",
		Password: "redis-pass",
	})
	if err != nil {
		t.Fatal(err)
	}
	if redisProfile.Port != 6379 || redisProfile.Database != "0" ||
		!redisProfile.HasPassword {
		t.Fatalf("redis profile = %+v", redisProfile)
	}
	if _, err := a.SaveProfile(model.Profile{
		Name: "bad-redis", Driver: "redis", Database: "not-a-number",
	}); err == nil {
		t.Fatal("redis profile with non-numeric database accepted")
	}
	mongoProfile, err := a.SaveProfile(model.Profile{
		Name: "docs", Driver: "mongodb", Host: "127.0.0.1",
		Database: "shop", Username: "app",
	})
	if err != nil {
		t.Fatal(err)
	}
	if mongoProfile.Port != 27017 {
		t.Fatalf("mongo profile = %+v", mongoProfile)
	}
	mssqlProfile, err := a.SaveProfile(model.Profile{
		Name: "erp", Driver: "sqlserver", Host: "db.example.com",
		Database: "erp", Username: "app",
	})
	if err != nil {
		t.Fatal(err)
	}
	if mssqlProfile.Port != 1433 || mssqlProfile.Schema != "dbo" {
		t.Fatalf("sqlserver profile = %+v", mssqlProfile)
	}
	oracleProfile, err := a.SaveProfile(model.Profile{
		Name: "erp-oracle", Driver: "oracle", Host: "db.example.com",
		Database: "FREEPDB1", Username: "app",
	})
	if err != nil {
		t.Fatal(err)
	}
	if oracleProfile.Port != 1521 {
		t.Fatalf("oracle profile = %+v", oracleProfile)
	}
	if _, err := a.SaveProfile(model.Profile{
		Name: "duck", Driver: "duckdb",
	}); err == nil {
		t.Fatal("unsupported driver accepted")
	}
	// SQL sessions refuse NoSQL profiles with Explore guidance.
	for _, id := range []int64{redisProfile.ID, mongoProfile.ID} {
		if _, err := a.ConnectProfile(id); err == nil ||
			!strings.Contains(err.Error(), "Explore tab") {
			t.Fatalf("ConnectProfile(%d) err = %v", id, err)
		}
	}
}

func TestNoSQLMutationGuards(t *testing.T) {
	a := testApp(t)
	readOnlyRedis, err := a.SaveProfile(model.Profile{
		Name: "cache-ro", Driver: "redis", Host: "127.0.0.1", ReadOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Read-only rejects before any network attempt.
	if _, err := a.RedisDeleteKey(readOnlyRedis.ID, "k", true); err == nil ||
		!strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only redis delete err = %v", err)
	}
	if _, err := a.RedisSetString(readOnlyRedis.ID, "k", "v", true); err == nil {
		t.Fatal("read-only redis set accepted")
	}
	writableMongo, err := a.SaveProfile(model.Profile{
		Name: "docs", Driver: "mongodb", Host: "127.0.0.1", Database: "shop",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Missing confirm rejects before connecting.
	if _, err := a.MongoDeleteDocument(writableMongo.ID, "c", `"1"`, false); err == nil ||
		!strings.Contains(err.Error(), "Confirmation required") {
		t.Fatalf("unconfirmed mongo delete err = %v", err)
	}
	if _, err := a.MongoInsertDocument(writableMongo.ID, "c", `{"a":1}`, false); err == nil {
		t.Fatal("unconfirmed mongo insert accepted")
	}
	// Wrong-driver profile IDs are rejected clearly.
	if _, err := a.RedisScan(writableMongo.ID, "*", 0, 10); err == nil ||
		!strings.Contains(err.Error(), "not redis") {
		t.Fatalf("wrong-driver scan err = %v", err)
	}
	// Nothing was audited for rejected mutations.
	audit, err := a.ListAudit(10)
	if err != nil || len(audit) != 0 {
		t.Fatalf("audit = %+v err=%v", audit, err)
	}
}

func TestOpenDataFileCreatesReadOnlyProfile(t *testing.T) {
	a := testApp(t)
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "sales.csv")
	if err := os.WriteFile(csvPath,
		[]byte("id,item\n1,tea\n2,coffee\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := a.OpenDataFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	if result.ProfileID == 0 || !result.Profile.ReadOnly ||
		result.Profile.Driver != "sqlite" ||
		result.Profile.Path != result.TempDbPath ||
		result.Table != "sales" || result.RowCount != 2 {
		t.Fatalf("result = %+v", result)
	}
	// The saved profile connects and the table is queryable;
	// read-only blocks writes through the normal guard.
	session, err := a.ConnectProfile(result.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(session.ID)
	tables, err := a.ListTables(session.ID)
	if err != nil || len(tables) != 1 || tables[0].Name != "sales" {
		t.Fatalf("tables = %+v err=%v", tables, err)
	}
	if _, err := a.RunQuery(session.ID,
		"INSERT INTO sales(id, item) VALUES (3, 'x')"); err == nil {
		t.Fatal("write to read-only file profile accepted")
	}
	stats, err := a.GetPerfStats(session.ID)
	if err != nil || stats.Driver != "sqlite" || stats.DatabaseSizeBytes <= 0 {
		t.Fatalf("perf stats = %+v err=%v", stats, err)
	}
	grants, err := a.ListUsersGrants(session.ID)
	if err != nil || grants.Supported {
		t.Fatalf("grants = %+v err=%v", grants, err)
	}
}
