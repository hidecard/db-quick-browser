package app

// Live-server Phase 7-9 tests (DDL designer, XLSX/JSON import,
// restore round-trip, index advisor, data diff/sync, anonymize,
// scheduled export, global search, data quality, read-only layer 3,
// Redis/Mongo app bindings, PostGIS/pgvector). Skipped unless the
// matching env var is set, same convention as phase4_live_test.go:
//
//	DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 \
//	DBQB_LIVE_PG_PORT=55432 DBQB_LIVE_MYSQL_PORT=53306 \
//	DBQB_TEST_REDIS_ADDR=127.0.0.1:56379 DBQB_TEST_REDIS_PASS="$DBQB_TEST_USER_PASSWORD" \
//	DBQB_TEST_MONGO_URI=mongodb://127.0.0.1:57017/dbqb_test \
//	go test -p 1 ./... -run Live -v
//
// -p 1 matters: the restore round-trip restores a whole-database
// dump, so live packages must not run against the same database in
// parallel. See docker-compose.test.yml for a ready-made stack.
// Point everything at throwaway databases; tests create/drop their
// own dbqb_p79_* tables/keys/collections.

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/export"
	"dbquickbrowser/internal/model"
)

func liveConnect(t *testing.T, a *App, profile model.Profile) (model.Profile, string) {
	t.Helper()
	saved, err := a.SaveProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.ConnectProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Disconnect(info.ID) })
	return saved, info.ID
}

func liveExec(t *testing.T, a *App, sessionID string, stmts ...string) {
	t.Helper()
	for _, stmt := range stmts {
		if _, err := a.RunQuery(sessionID, stmt); err != nil {
			t.Fatalf("exec %q: %v", stmt, err)
		}
	}
}

func liveCount(t *testing.T, a *App, sessionID, table string) string {
	t.Helper()
	res, err := a.RunQuery(sessionID, "SELECT COUNT(*) FROM "+table)
	if err != nil || len(res.Rows) != 1 {
		t.Fatalf("count %s: %+v %v", table, res, err)
	}
	return res.Rows[0][0].Value
}

var p79Tables = []string{
	"dbqb_p79_anon", "dbqb_p79_dst", "dbqb_p79_src", "dbqb_p79_json",
	"dbqb_p79_xlsx", "dbqb_p79_users", "dbqb_p79_orgs",
}

func exerciseLivePhase79(t *testing.T, driver string, defaultPort int) {
	t.Helper()
	a := testApp(t)
	decimalType := "NUMERIC"
	if driver == "mysql" {
		decimalType = "DECIMAL"
	}
	profile := liveAppProfile(driver, defaultPort)
	profile.Name = "live-p79-" + driver
	saved, sessionID := liveConnect(t, a, profile)

	drop := func() {
		for _, table := range p79Tables {
			_, _ = a.RunQuery(sessionID, "DROP TABLE IF EXISTS "+table)
		}
	}
	drop()
	t.Cleanup(drop)

	// --- Phase 7: DDL designer create/alter/drop apply ---
	apply := func(req model.DDLRequest) {
		t.Helper()
		preview, err := a.PreviewDDL(sessionID, req)
		if err != nil {
			t.Fatalf("preview ddl %+v: %v", req.Action, err)
		}
		req.ConfirmText = preview.ConfirmText
		if _, err := a.ApplyDDL(sessionID, req); err != nil {
			t.Fatalf("apply ddl %s %s (%v): %v", req.Action, req.Table, preview.Statements, err)
		}
	}
	apply(model.DDLRequest{Action: "create_table", Table: "dbqb_p79_orgs",
		Columns: []model.DesignerColumn{
			{Name: "id", Type: "BIGINT", PrimaryKey: true, AutoIncrement: true},
			{Name: "name", Type: "VARCHAR", Length: 100},
		}})
	apply(model.DDLRequest{Action: "create_table", Table: "dbqb_p79_users",
		Columns: []model.DesignerColumn{
			{Name: "id", Type: "BIGINT", PrimaryKey: true, AutoIncrement: true},
			{Name: "org_id", Type: "BIGINT", Nullable: true, RefTable: "dbqb_p79_orgs", RefColumn: "id"},
			{Name: "name", Type: "VARCHAR", Length: 100},
			{Name: "email", Type: "VARCHAR", Length: 200, Nullable: true},
			{Name: "balance", Type: decimalType, Precision: 10, Scale: 2, Nullable: true},
		}})
	liveExec(t, a, sessionID,
		"INSERT INTO dbqb_p79_orgs (name) VALUES ('Acme'), ('Globex')",
		`INSERT INTO dbqb_p79_users (org_id, name, email, balance) VALUES
			(1, 'Arkar', 'arkar@example.com', 1500.50),
			(1, 'Thiri', 'thiri@example.com', 200.00),
			(2, 'May', NULL, 0),
			(NULL, 'Ko', 'ko@example.com', 75.25)`)
	if got := liveCount(t, a, sessionID, "dbqb_p79_users"); got != "4" {
		t.Fatalf("users count = %s", got)
	}
	apply(model.DDLRequest{Action: "add_column", Table: "dbqb_p79_users",
		Column: model.DesignerColumn{Name: "note", Type: "TEXT", Nullable: true}})
	apply(model.DDLRequest{Action: "rename_column", Table: "dbqb_p79_users",
		Column: model.DesignerColumn{Name: "note"}, NewName: "remark"})
	apply(model.DDLRequest{Action: "add_index", Table: "dbqb_p79_users",
		IndexName: "dbqb_p79_users_email_idx", IndexColumns: []string{"email"}})
	detail, err := a.DescribeTable(sessionID, "dbqb_p79_users")
	if err != nil {
		t.Fatal(err)
	}
	cols := map[string]bool{}
	for _, c := range detail.Columns {
		cols[c.Name] = true
	}
	if !cols["remark"] || cols["note"] {
		t.Fatalf("rename_column not applied: %+v", detail.Columns)
	}
	indexSeen := false
	for _, ix := range detail.Indexes {
		if ix.Name == "dbqb_p79_users_email_idx" {
			indexSeen = true
		}
	}
	if !indexSeen {
		t.Fatalf("add_index not applied: %+v", detail.Indexes)
	}
	apply(model.DDLRequest{Action: "drop_index", Table: "dbqb_p79_users",
		IndexName: "dbqb_p79_users_email_idx"})
	apply(model.DDLRequest{Action: "drop_column", Table: "dbqb_p79_users",
		Column: model.DesignerColumn{Name: "remark"}})
	detail, err = a.DescribeTable(sessionID, "dbqb_p79_users")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range detail.Columns {
		if c.Name == "remark" {
			t.Fatal("drop_column not applied")
		}
	}

	// --- Phase 7: index advisor stats/suggestion ---
	analysis, err := a.AnalyzeIndexes(sessionID, "dbqb_p79_users")
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Indexes) == 0 {
		t.Fatalf("advisor saw no indexes: %+v", analysis)
	}
	orgSuggestion := false
	for _, s := range analysis.Suggestions {
		for _, col := range s.Columns {
			if col == "org_id" {
				orgSuggestion = true
			}
		}
	}
	// InnoDB auto-creates an index for every FK, so on MySQL the
	// advisor correctly stays silent and org_id is already indexed;
	// PostgreSQL has no such index and must get the suggestion.
	orgIndexed := false
	for _, ix := range analysis.Indexes {
		for _, col := range ix.Columns {
			if col == "org_id" {
				orgIndexed = true
			}
		}
	}
	if !orgSuggestion && !orgIndexed {
		t.Fatalf("advisor neither suggested nor saw an index on FK org_id: %+v", analysis)
	}
	if driver == "postgres" && !orgSuggestion {
		t.Fatalf("postgres advisor did not suggest indexing FK org_id: %+v", analysis.Suggestions)
	}
	advice, err := a.ExplainWithAdvice(sessionID,
		"SELECT * FROM dbqb_p79_users WHERE org_id = 1", false)
	if err != nil || advice.Explain.Root == nil {
		t.Fatalf("explain advice: %+v %v", advice, err)
	}

	// --- XLSX + JSON import (Phase 5 formats, live dialect) ---
	dir := t.TempDir()
	xlsxPath := filepath.Join(dir, "people.xlsx")
	file, err := os.Create(xlsxPath)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := export.New(file, "xlsx", mustDialect(t, a, sessionID), "dbqb_p79_xlsx",
		[]model.ColumnInfo{{Name: "id", Type: "BIGINT"}, {Name: "name", Type: "TEXT"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range [][]any{{int64(1), "May Thu"}, {int64(2), "Ko Zaw"}} {
		if err := stream.WriteRow(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	file.Close()
	imported, err := a.ImportData(sessionID, model.CSVImportRequest{
		FilePath: xlsxPath, Table: "dbqb_p79_xlsx", CreateTable: true,
		HasHeader: true, ConflictMode: "abort",
	})
	if err != nil || imported.RowsInserted != 2 {
		t.Fatalf("xlsx import = %+v %v", imported, err)
	}
	jsonPath := filepath.Join(dir, "people.json")
	if err := os.WriteFile(jsonPath, []byte(
		`[{"id":1,"name":"Aye","meta":{"role":"admin"}},{"id":2,"name":"Bo","meta":null}]`),
		0o600); err != nil {
		t.Fatal(err)
	}
	imported, err = a.ImportData(sessionID, model.CSVImportRequest{
		FilePath: jsonPath, Table: "dbqb_p79_json", CreateTable: true,
		HasHeader: true, ConflictMode: "abort",
	})
	if err != nil || imported.RowsInserted != 2 {
		t.Fatalf("json import = %+v %v", imported, err)
	}
	if got := liveCount(t, a, sessionID, "dbqb_p79_json"); got != "2" {
		t.Fatalf("json table count = %s", got)
	}

	// --- Phase 9: global search + data quality ---
	search, err := a.GlobalSearch(model.GlobalSearchRequest{
		SessionID: sessionID, Term: "arkar", LimitPerTable: 20, JobID: "p79-search"})
	if err != nil || search.TotalHits < 1 {
		t.Fatalf("global search = %+v %v", search, err)
	}
	hitInUsers := false
	for _, tbl := range search.Tables {
		if tbl.Table == "dbqb_p79_users" && len(tbl.Hits) > 0 {
			hitInUsers = true
		}
	}
	if !hitInUsers {
		t.Fatalf("global search missed dbqb_p79_users: %+v", search.Tables)
	}
	report, err := a.RunQualityChecks(sessionID, "dbqb_p79_users")
	if err != nil || report.RowCount != 4 || len(report.Columns) == 0 {
		t.Fatalf("quality = %+v %v", report, err)
	}

	// --- Phase 8: data diff + sync apply ---
	liveExec(t, a, sessionID,
		"CREATE TABLE dbqb_p79_src (id BIGINT PRIMARY KEY, name VARCHAR(100) NOT NULL)",
		"CREATE TABLE dbqb_p79_dst (id BIGINT PRIMARY KEY, name VARCHAR(100) NOT NULL)",
		"INSERT INTO dbqb_p79_src VALUES (1,'Aye'),(2,'Bo'),(3,'Cho')",
		"INSERT INTO dbqb_p79_dst VALUES (1,'Aye'),(2,'Changed'),(4,'Extra')")
	diffReq := model.DataDiffRequest{SourceSession: sessionID, SourceTable: "dbqb_p79_src",
		TargetSession: sessionID, TargetTable: "dbqb_p79_dst"}
	diff, err := a.DataDiff(diffReq)
	if err != nil || diff.Added != 1 || diff.Removed != 1 || diff.Changed != 1 {
		t.Fatalf("diff = %+v %v", diff, err)
	}
	syncPreview, err := a.PreviewDataSync(diffReq)
	if err != nil || syncPreview.Inserts != 1 || syncPreview.Updates != 1 || syncPreview.Deletes != 1 {
		t.Fatalf("sync preview = %+v %v", syncPreview, err)
	}
	applied, err := a.ApplyDataSync(syncPreview.Token)
	if err != nil || applied.Applied != 3 {
		t.Fatalf("sync apply = %+v %v", applied, err)
	}
	diff, err = a.DataDiff(diffReq)
	if err != nil || diff.Added+diff.Removed+diff.Changed != 0 {
		t.Fatalf("diff after sync = %+v %v", diff, err)
	}

	// --- Phase 8: anonymize copy ---
	anonReq := model.AnonymizeRequest{SourceSession: sessionID, SourceTable: "dbqb_p79_users",
		TargetSession: sessionID, TargetTable: "dbqb_p79_anon", CreateTable: true, Seed: 7}
	if _, err := a.PreviewAnonymize(anonReq); err != nil {
		t.Fatal(err)
	}
	anon, err := a.ApplyAnonymize(anonReq)
	if err != nil || anon.Copied != 4 {
		t.Fatalf("anonymize = %+v %v", anon, err)
	}
	page, err := a.FetchPage(sessionID, model.PageRequest{
		Table: "dbqb_p79_anon", Page: 1, PageSize: 10, SortColumn: "id"})
	if err != nil || len(page.Rows) != 4 {
		t.Fatalf("anon page = %+v %v", page, err)
	}
	nameIdx, emailIdx := -1, -1
	for i, c := range page.Columns {
		switch c.Name {
		case "name":
			nameIdx = i
		case "email":
			emailIdx = i
		}
	}
	for _, row := range page.Rows {
		if row[nameIdx].Value == "Arkar" || row[emailIdx].Value == "arkar@example.com" {
			t.Fatalf("anonymize leaked original values: %+v", row)
		}
	}

	// --- Phase 8: scheduled export run-now ---
	folder := t.TempDir()
	schedule, err := a.SaveSchedule(model.ExportSchedule{
		Name: "p79-nightly", ProfileID: saved.ID, Table: "dbqb_p79_users",
		Format: "csv", Folder: folder, Frequency: "daily", TimeOfDay: "02:00", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	run, err := a.RunScheduleNow(schedule.ID)
	if err != nil || run.Status != "ok" {
		t.Fatalf("schedule run = %+v %v", run, err)
	}
	content, err := os.ReadFile(run.Path)
	if err != nil || !strings.Contains(string(content), "Arkar") {
		t.Fatalf("scheduled export content err=%v:\n%s", err, content)
	}

	// --- Read-only: app guard + layer-3 DB session refusal ---
	roProfile := profile
	roProfile.Name = "live-p79-ro-" + driver
	roProfile.ReadOnly = true
	_, roSession := liveConnect(t, a, roProfile)
	if _, err := a.RunQuery(roSession,
		"UPDATE dbqb_p79_users SET name = 'x' WHERE id = 1"); err == nil {
		t.Fatal("read-only session allowed UPDATE through RunQuery")
	}
	roSess, err := a.getSession(roSession)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := roSess.db.ExecContext(ctx,
		"UPDATE dbqb_p79_users SET name = 'x' WHERE id = 1"); err == nil {
		t.Fatal("read-only DB session allowed UPDATE (layer 3 failed)")
	} else {
		t.Logf("%s layer-3 refusal: %v", driver, err)
	}
	if got := liveCount(t, a, roSession, "dbqb_p79_users"); got != "4" {
		t.Fatalf("read-only count = %s", got)
	}

	// --- Phase 7: restore round-trip (dump -> drop -> restore) ---
	sess, err := a.getSession(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	dumpPath := filepath.Join(dir, "dump.sql")
	backup, err := a.backupToPath(sess, "p79-backup", dumpPath)
	if err != nil || backup.Tables < 2 || backup.Rows < 4 {
		t.Fatalf("backup = %+v %v", backup, err)
	}
	liveExec(t, a, sessionID, "DROP TABLE dbqb_p79_users")
	preview, err := a.PreviewRestore(sessionID, dumpPath)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := a.RestoreDatabase(sessionID, model.RestoreRequest{
		FilePath: dumpPath, ConfirmText: preview.TargetProfile, ExtraConfirm: true})
	if err != nil || restored.Error != "" || restored.Executed == 0 {
		t.Fatalf("restore = %+v %v", restored, err)
	}
	if got := liveCount(t, a, sessionID, "dbqb_p79_users"); got != "4" {
		t.Fatalf("users count after restore = %s", got)
	}
	res, err := a.RunQuery(sessionID,
		"SELECT name FROM dbqb_p79_users WHERE email = 'arkar@example.com'")
	if err != nil || len(res.Rows) != 1 || res.Rows[0][0].Value != "Arkar" {
		t.Fatalf("restored row = %+v %v", res, err)
	}
}

func mustDialect(t *testing.T, a *App, sessionID string) drivers.Dialect {
	t.Helper()
	sess, err := a.getSession(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	return sess.dialect
}

func TestLivePhase79Postgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	exerciseLivePhase79(t, "postgres", 5432)
}

func TestLivePhase79MySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	exerciseLivePhase79(t, "mysql", 3306)
}

// PostGIS + pgvector against a dedicated database (extensions pollute
// a shared dump with spatial_ref_sys etc.). Skips cleanly when the
// extensions are not installed on the server.
func TestLivePostgresExtensions(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	a := testApp(t)
	admin := liveAppProfile("postgres", 5432)
	admin.Name = "live-p79-ext-admin"
	_, adminSession := liveConnect(t, a, admin)
	// CREATE DATABASE cannot run in a transaction; ignore "exists".
	_, _ = a.RunQuery(adminSession, "CREATE DATABASE dbqb_ext_test")

	profile := liveAppProfile("postgres", 5432)
	profile.Name = "live-p79-ext"
	profile.Database = "dbqb_ext_test"
	_, sessionID := liveConnect(t, a, profile)
	for _, ext := range []string{"postgis", "vector"} {
		if _, err := a.RunQuery(sessionID, "CREATE EXTENSION IF NOT EXISTS "+ext); err != nil {
			t.Skipf("extension %s unavailable on this server: %v", ext, err)
		}
	}
	liveExec(t, a, sessionID,
		"DROP TABLE IF EXISTS dbqb_p79_places",
		`CREATE TABLE dbqb_p79_places (
			id BIGINT PRIMARY KEY, name TEXT,
			loc GEOMETRY(Point, 4326), embedding VECTOR(3))`,
		`INSERT INTO dbqb_p79_places VALUES
			(1, 'Yangon', ST_SetSRID(ST_MakePoint(96.17, 16.84), 4326), '[1,0,0]'),
			(2, 'Mandalay', ST_SetSRID(ST_MakePoint(96.08, 21.98), 4326), '[0,1,0]')`)
	t.Cleanup(func() {
		_, _ = a.RunQuery(sessionID, "DROP TABLE IF EXISTS dbqb_p79_places")
	})
	geo, err := a.GetGeoPreview(sessionID, "dbqb_p79_places", "loc", 10)
	if err != nil || len(geo.Rows) != 2 || geo.BBox == nil {
		t.Fatalf("geo preview = %+v %v", geo, err)
	}
	if geo.BBox.MinX > 96.08 || geo.BBox.MaxY < 21.98 {
		t.Fatalf("geo bbox = %+v", geo.BBox)
	}
	vec, err := a.VectorSimilarity(model.VectorSimilarityRequest{
		SessionID: sessionID, Table: "dbqb_p79_places", Column: "embedding",
		QueryVector: "[1, 0, 0]", Metric: "cosine", Limit: 2})
	if err != nil || len(vec.Matches) != 2 || vec.Matches[0].Distance != 0 {
		t.Fatalf("vector similarity = %+v %v", vec, err)
	}
}

// --- Redis app bindings (RESP client live verification) ---

// redisRaw sends one command over a plain socket; used to seed
// hash/list/set/zset keys the app bindings intentionally cannot create.
func redisRaw(t *testing.T, addr, username, password string, args ...string) string {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	reader := bufio.NewReader(conn)
	send := func(cmd ...string) string {
		var b strings.Builder
		fmt.Fprintf(&b, "*%d\r\n", len(cmd))
		for _, arg := range cmd {
			fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
		}
		if _, err := conn.Write([]byte(b.String())); err != nil {
			t.Fatal(err)
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(line)
	}
	if password != "" {
		auth := []string{"AUTH", password}
		if username != "" {
			auth = []string{"AUTH", username, password}
		}
		if reply := send(auth...); !strings.HasPrefix(reply, "+OK") {
			t.Fatalf("raw AUTH reply = %q", reply)
		}
	}
	return send(args...)
}

func TestLiveRedisApp(t *testing.T) {
	addr := os.Getenv("DBQB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("DBQB_TEST_REDIS_ADDR not set")
	}
	host, portText, _ := strings.Cut(addr, ":")
	port, _ := strconv.Atoi(portText)
	if port == 0 {
		port = 6379
	}
	password := os.Getenv("DBQB_TEST_REDIS_PASS")
	username := os.Getenv("DBQB_TEST_REDIS_USER")
	a := testApp(t)
	profile, err := a.SaveProfile(model.Profile{
		Name: "live-redis", Driver: "redis", Host: host, Port: port, Username: username,
		Database: os.Getenv("DBQB_TEST_REDIS_DB"), Password: password,
		TLSMode: "disable", ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	prefix := "dbqb:p79:"
	keys := []string{"str", "hash", "list", "set", "zset"}
	cleanup := func() {
		for _, k := range keys {
			_, _ = a.RedisDeleteKey(profile.ID, prefix+k, true)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	// String CRUD + TTL through the app (internal RESP client, auth).
	if _, err := a.RedisSetString(profile.ID, prefix+"str", "hello", true); err != nil {
		t.Fatal(err)
	}
	detail, err := a.RedisGetKey(profile.ID, prefix+"str")
	if err != nil || detail.Type != "string" || detail.Value != "hello" {
		t.Fatalf("string detail = %+v %v", detail, err)
	}
	if _, err := a.RedisSetTTL(profile.ID, prefix+"str", 120, true); err != nil {
		t.Fatal(err)
	}
	detail, err = a.RedisGetKey(profile.ID, prefix+"str")
	if err != nil || detail.TTLSeconds <= 0 || detail.TTLSeconds > 120 {
		t.Fatalf("ttl detail = %+v %v", detail, err)
	}
	scan, err := a.RedisScan(profile.ID, prefix+"*", 0, 100)
	if err != nil || len(scan.Keys) == 0 {
		t.Fatalf("scan = %+v %v", scan, err)
	}

	// Seed collection types raw, read them back through the app.
	redisRaw(t, addr, username, password, "HSET", prefix+"hash", "name", "Arkar", "city", "Yangon")
	redisRaw(t, addr, username, password, "RPUSH", prefix+"list", "one", "two", "three")
	redisRaw(t, addr, username, password, "SADD", prefix+"set", "a", "b")
	redisRaw(t, addr, username, password, "ZADD", prefix+"zset", "1.5", "low", "9", "high")
	want := map[string]struct {
		typ  string
		size int64
	}{
		"hash": {"hash", 2}, "list": {"list", 3},
		"set": {"set", 2}, "zset": {"zset", 2},
	}
	for key, w := range want {
		detail, err := a.RedisGetKey(profile.ID, prefix+key)
		if err != nil || detail.Type != w.typ || detail.Size != w.size || len(detail.Entries) == 0 {
			t.Fatalf("%s detail = %+v %v", key, detail, err)
		}
	}
	// Wrong password must fail (auth really goes over the wire).
	if password != "" {
		bad, err := a.SaveProfile(model.Profile{
			Name: "live-redis-bad", Driver: "redis", Host: host, Port: port,
			Password: "wrong-" + password, TLSMode: "disable",
			ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.RedisScan(bad.ID, "*", 0, 10); err == nil {
			t.Fatal("redis scan with wrong password succeeded")
		}
	}
	// Read-only profile refuses every mutation.
	ro, err := a.SaveProfile(model.Profile{
		Name: "live-redis-ro", Driver: "redis", Host: host, Port: port, Username: username,
		Database: os.Getenv("DBQB_TEST_REDIS_DB"), Password: password,
		ReadOnly: true, TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RedisSetString(ro.ID, prefix+"str", "x", true); err == nil {
		t.Fatal("read-only redis set accepted")
	}
	if _, err := a.RedisDeleteKey(ro.ID, prefix+"str", true); err == nil {
		t.Fatal("read-only redis delete accepted")
	}
	if _, err := a.RedisSetTTL(ro.ID, prefix+"str", 10, true); err == nil {
		t.Fatal("read-only redis TTL accepted")
	}
	if detail, err := a.RedisGetKey(ro.ID, prefix+"str"); err != nil || detail.Value != "hello" {
		t.Fatalf("read-only redis get = %+v %v", detail, err)
	}
}

// --- MongoDB app bindings ---

func TestLiveMongoApp(t *testing.T) {
	uri := os.Getenv("DBQB_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("DBQB_TEST_MONGO_URI not set")
	}
	profile := model.Profile{
		Name: "live-mongo", Driver: "mongodb", Host: "127.0.0.1", Port: 27017,
		Database: "dbqb_test", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(uri, "mongodb://"), "mongodb+srv://")
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		userinfo, hostpart := rest[:at], rest[at+1:]
		if user, pass, found := strings.Cut(userinfo, ":"); found {
			profile.Username, profile.Password = user, pass
		} else {
			profile.Username = userinfo
		}
		rest = hostpart
	}
	if slash := strings.Index(rest, "/"); slash >= 0 {
		if db := rest[slash+1:]; db != "" {
			profile.Database = strings.SplitN(db, "?", 2)[0]
		}
		rest = rest[:slash]
	}
	if host, portText, found := strings.Cut(rest, ":"); found {
		profile.Host = host
		profile.Port, _ = strconv.Atoi(portText)
	} else if rest != "" {
		profile.Host = rest
	}

	a := testApp(t)
	saved, err := a.SaveProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	collection := "dbqb_p79_docs"
	inserted, err := a.MongoInsertDocument(saved.ID, collection,
		`{"name":"Aye","n":1}`, true)
	if err != nil || inserted.InsertedID == "" {
		t.Fatalf("mongo insert = %+v %v", inserted, err)
	}
	t.Cleanup(func() {
		_, _ = a.MongoDeleteDocument(saved.ID, collection, inserted.InsertedID, true)
	})
	collections, err := a.MongoListCollections(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range collections {
		if c.Name == collection {
			found = true
		}
	}
	if !found {
		t.Fatalf("collection missing: %+v", collections)
	}
	result, err := a.MongoFind(saved.ID, collection, `{"name":"Aye"}`, 10)
	if err != nil || len(result.Documents) != 1 {
		t.Fatalf("mongo find = %+v %v", result, err)
	}
	updated, err := a.MongoUpdateDocument(saved.ID, collection,
		inserted.InsertedID, `{"name":"Bo","n":2}`, true)
	if err != nil || updated.Affected != 1 {
		t.Fatalf("mongo update = %+v %v", updated, err)
	}
	result, err = a.MongoFind(saved.ID, collection, `{"name":"Bo"}`, 10)
	if err != nil || len(result.Documents) != 1 {
		t.Fatalf("mongo find after update = %+v %v", result, err)
	}
	// Read-only profile refuses mutations but can read.
	roProfile := profile
	roProfile.Name = "live-mongo-ro"
	roProfile.ReadOnly = true
	ro, err := a.SaveProfile(roProfile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.MongoInsertDocument(ro.ID, collection, `{"x":1}`, true); err == nil {
		t.Fatal("read-only mongo insert accepted")
	}
	if _, err := a.MongoDeleteDocument(ro.ID, collection, inserted.InsertedID, true); err == nil {
		t.Fatal("read-only mongo delete accepted")
	}
	if _, err := a.MongoFind(ro.ID, collection, `{}`, 10); err != nil {
		t.Fatalf("read-only mongo find: %v", err)
	}
	deleted, err := a.MongoDeleteDocument(saved.ID, collection, inserted.InsertedID, true)
	if err != nil || deleted.Affected != 1 {
		t.Fatalf("mongo delete = %+v %v", deleted, err)
	}
}

// --- SQL Server app bindings (CI service container; no local server) ---
// Env: DBQB_TEST_MSSQL_HOST/PORT/USER/PASS/DB. The database must exist
// (CI creates it); the login needs db_owner on it.
func TestLiveSQLServerApp(t *testing.T) {
	host := os.Getenv("DBQB_TEST_MSSQL_HOST")
	if host == "" {
		t.Skip("DBQB_TEST_MSSQL_HOST not set")
	}
	port, _ := strconv.Atoi(os.Getenv("DBQB_TEST_MSSQL_PORT"))
	if port == 0 {
		port = 1433
	}
	envOr := func(key, fallback string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return fallback
	}
	a := testApp(t)
	profile := model.Profile{
		Name: "live-mssql", Driver: "sqlserver", Host: host, Port: port,
		Database: envOr("DBQB_TEST_MSSQL_DB", "dbqb_test"),
		Username: envOr("DBQB_TEST_MSSQL_USER", "sa"),
		Password: os.Getenv("DBQB_TEST_MSSQL_PASS"),
		Schema:   "dbo", TLSMode: "disable",
		ConnectTimeoutSec: 10, QueryTimeoutSec: 30,
	}
	_, sessionID := liveConnect(t, a, profile)
	liveExec(t, a, sessionID,
		"DROP TABLE IF EXISTS dbo.dbqb_p79_users",
		`CREATE TABLE dbo.dbqb_p79_users (
			id INT IDENTITY(1,1) PRIMARY KEY,
			name NVARCHAR(100) NOT NULL, email NVARCHAR(200) NULL)`,
		"INSERT INTO dbo.dbqb_p79_users(name, email) VALUES (N'Aye', N'aye@example.com'), (N'Bo', NULL)")
	t.Cleanup(func() {
		_, _ = a.RunQuery(sessionID, "DROP TABLE IF EXISTS dbo.dbqb_p79_users")
	})
	tables, err := a.ListTables(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tbl := range tables {
		if tbl.Name == "dbqb_p79_users" {
			found = true
		}
	}
	if !found {
		t.Fatalf("dbqb_p79_users missing: %+v", tables)
	}
	page, err := a.FetchPage(sessionID, model.PageRequest{
		Table: "dbqb_p79_users", Page: 1, PageSize: 10, SortColumn: "id"})
	if err != nil || len(page.Rows) != 2 {
		t.Fatalf("mssql page = %+v %v", page, err)
	}
	liveExec(t, a, sessionID,
		"UPDATE dbo.dbqb_p79_users SET email = N'bo@example.com' WHERE name = N'Bo'")
	if got := liveCount(t, a, sessionID, "dbo.dbqb_p79_users"); got != "2" {
		t.Fatalf("mssql count = %s", got)
	}
	// Read-only guard (layer 3 is documented best-effort on SQL Server).
	roProfile := profile
	roProfile.Name = "live-mssql-ro"
	roProfile.ReadOnly = true
	_, roSession := liveConnect(t, a, roProfile)
	if _, err := a.RunQuery(roSession,
		"UPDATE dbo.dbqb_p79_users SET name = N'x' WHERE id = 1"); err == nil {
		t.Fatal("read-only sqlserver session allowed UPDATE")
	}
}
