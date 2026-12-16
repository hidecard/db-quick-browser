package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

// Studio Phases 5/6 end-to-end on real SQLite files: compare
// (dev source vs prod target) -> ignore -> save comparison ->
// generate/save plan -> duplicate refused -> validate -> gates
// (read-only, typed confirm) -> checkpoint+execute -> verify ->
// rollback -> history/audit. Plus HTML report + file export.
func TestAppMigrationStudioFlow(t *testing.T) {
	a := testApp(t)
	source := connectSQLiteWithDDL(t, a, "dev-source", false,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL, phone TEXT)`,
		`CREATE INDEX idx_users_email ON users (email)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER REFERENCES users (id))`,
		`CREATE VIEW user_view AS SELECT id, email, phone FROM users`,
	)
	target := connectSQLiteWithDDL(t, a, "prod-target", false,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL, legacy TEXT)`,
		`CREATE VIEW user_view AS SELECT id, email FROM users`,
	)
	req := model.StudioCompareRequest{
		Source: model.CompareSide{Kind: "session", ID: source.ID},
		Target: model.CompareSide{Kind: "session", ID: target.ID},
	}
	cmp, err := a.CompareStudio(req)
	if err != nil {
		t.Fatal(err)
	}
	if cmp.SourceLabel != "dev-source" || cmp.TargetLabel != "prod-target" {
		t.Fatalf("labels = %+v", cmp)
	}
	keys := map[string]bool{}
	for _, c := range cmp.Changes {
		keys[c.Key] = true
	}
	for _, want := range []string{"table:+orders", "col:+users.phone", "col:-users.legacy", "idx:+users.idx_users_email", "view:~user_view"} {
		if !keys[want] {
			t.Fatalf("compare changes %v missing %s", keys, want)
		}
	}
	// Ignore the view change; save the comparison + HTML report.
	req.Ignored = []string{"view:~user_view"}
	savedCmp, err := a.SaveComparison("dev vs prod", req)
	if err != nil || savedCmp.ID == 0 {
		t.Fatalf("save comparison: %+v %v", savedCmp, err)
	}
	if list, err := a.ListComparisons(); err != nil || len(list) != 1 {
		t.Fatalf("list comparisons: %v %v", list, err)
	}
	report, err := a.ComparisonReportHTML(req)
	if err != nil || !strings.Contains(report.HTML, "Schema comparison report") ||
		!strings.Contains(report.HTML, "Save as PDF") {
		t.Fatalf("report: %+v %v", report.Filename, err)
	}

	planReq := model.GeneratePlanRequest{Source: req.Source, Target: req.Target,
		Ignored: req.Ignored, Name: "sync prod to dev"}
	plan, err := a.GenerateMigrationPlan(planReq)
	if err != nil || !plan.Destructive || plan.Checksum == "" {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	saved, err := a.SaveMigrationPlan(planReq)
	if err != nil || saved.Status != "pending" || saved.Version == "" {
		t.Fatalf("save migration: %+v %v", saved, err)
	}
	// Duplicate (same checksum + target) refused.
	if _, err := a.SaveMigrationPlan(planReq); err == nil ||
		!strings.Contains(err.Error(), "identical migration") {
		t.Fatalf("duplicate save err = %v", err)
	}
	// Export files to a folder.
	folder := filepath.Join(t.TempDir(), "migrations")
	exported, err := a.ExportMigrationFiles(saved.ID, folder)
	if err != nil || len(exported.Files) != 3 {
		t.Fatalf("export: %+v %v", exported, err)
	}
	for _, f := range exported.Files {
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
	}
	// Validate + gates.
	v, err := a.ValidateMigration(saved.ID, target.ID)
	if err != nil || !v.OK || !v.ChecksumOK || v.Support != "transactional" {
		t.Fatalf("validate: %+v %v", v, err)
	}
	if _, err := a.ExecuteMigration(model.ExecuteMigrationRequest{
		MigrationID: saved.ID, SessionID: target.ID, Direction: "up",
		ConfirmText: "wrong name",
	}); err == nil || !strings.Contains(err.Error(), "Type the target profile name") {
		t.Fatalf("typed-confirm gate err = %v", err)
	}
	// Execute with checkpoint; verify must show only the ignored
	// view difference excluded => remaining 0.
	run, err := a.ExecuteMigration(model.ExecuteMigrationRequest{
		MigrationID: saved.ID, SessionID: target.ID, Direction: "up",
		ConfirmText: "prod-target", Checkpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "applied" || run.Remaining != 0 || run.Checkpoint == "" ||
		!strings.Contains(run.Checkpoint, "snapshot") {
		t.Fatalf("run = %+v", run)
	}
	if !strings.Contains(run.Checkpoint, "SQLite file backup") {
		t.Fatalf("sqlite file checkpoint missing: %q", run.Checkpoint)
	}
	// Rollback, then history shows both runs.
	down, err := a.ExecuteMigration(model.ExecuteMigrationRequest{
		MigrationID: saved.ID, SessionID: target.ID, Direction: "down",
		ConfirmText: "prod-target",
	})
	if err != nil || down.Status != "rolled-back" {
		t.Fatalf("rollback: %+v %v", down, err)
	}
	runs, err := a.ListMigrationRuns(saved.ID)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs: %v %v", runs, err)
	}
	if m, err := a.GetMigration(saved.ID); err != nil || m.Status != "rolled-back" {
		t.Fatalf("migration status: %+v %v", m, err)
	}
	audit, err := a.ListAudit(50)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, e := range audit {
		kinds[e.Kind] = true
	}
	for _, want := range []string{"comparison-save", "migration-save", "migration-export", "migration-applied", "migration-rolled-back"} {
		if !kinds[want] {
			t.Fatalf("audit kinds %v missing %s", kinds, want)
		}
	}
	if matrix := a.DriverSupportMatrix(); len(matrix) != 5 {
		t.Fatalf("matrix = %v", matrix)
	}
}

// Read-only target refused by the backend; snapshot-vs-snapshot
// compare works offline; failed migration records recovery state.
func TestAppMigrationGatesAndFailure(t *testing.T) {
	a := testApp(t)
	source := connectSQLiteWithDDL(t, a, "gate-source", false,
		`CREATE TABLE t (id INTEGER PRIMARY KEY, extra TEXT)`)
	roTarget := connectSQLiteWithDDL(t, a, "gate-target", true,
		`CREATE TABLE t (id INTEGER PRIMARY KEY)`)
	planReq := model.GeneratePlanRequest{
		Source: model.CompareSide{Kind: "session", ID: source.ID},
		Target: model.CompareSide{Kind: "session", ID: roTarget.ID},
		Name:   "gate test",
	}
	saved, err := a.SaveMigrationPlan(planReq)
	if err != nil {
		t.Fatal(err)
	}
	v, err := a.ValidateMigration(saved.ID, roTarget.ID)
	if err != nil || v.OK || !v.ReadOnly {
		t.Fatalf("read-only validate: %+v %v", v, err)
	}
	if _, err := a.ExecuteMigration(model.ExecuteMigrationRequest{
		MigrationID: saved.ID, SessionID: roTarget.ID, Direction: "up",
		ConfirmText: "gate-target",
	}); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only execute err = %v", err)
	}
	// Snapshot vs snapshot compare.
	snapA, err := a.CaptureSchemaSnapshot(source.ID, "source snap")
	if err != nil {
		t.Fatal(err)
	}
	snapB, err := a.CaptureSchemaSnapshot(roTarget.ID, "target snap")
	if err != nil {
		t.Fatal(err)
	}
	cmp, err := a.CompareStudio(model.StudioCompareRequest{
		Source: model.CompareSide{Kind: "snapshot", ID: strconv.FormatInt(snapA.ID, 10)},
		Target: model.CompareSide{Kind: "snapshot", ID: strconv.FormatInt(snapB.ID, 10)},
	})
	if err != nil || len(cmp.Changes) != 1 || cmp.Changes[0].Key != "col:+t.extra" {
		t.Fatalf("snapshot compare: %+v %v", cmp.Changes, err)
	}
	// Failed migration: plan adds a table that already exists by
	// execute time (created after planning) -> recorded failure
	// with recovery guidance, status failed.
	failSource := connectSQLiteWithDDL(t, a, "fail-source", false,
		`CREATE TABLE base (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE added (id INTEGER PRIMARY KEY)`)
	failTarget := connectSQLiteWithDDL(t, a, "fail-target", false,
		`CREATE TABLE base (id INTEGER PRIMARY KEY)`)
	failSaved, err := a.SaveMigrationPlan(model.GeneratePlanRequest{
		Source: model.CompareSide{Kind: "session", ID: failSource.ID},
		Target: model.CompareSide{Kind: "session", ID: failTarget.ID},
		Name:   "will fail",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(failTarget.ID, `CREATE TABLE added (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	run, err := a.ExecuteMigration(model.ExecuteMigrationRequest{
		MigrationID: failSaved.ID, SessionID: failTarget.ID, Direction: "up",
		ConfirmText: "fail-target", Checkpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "failed" || run.Recovery == "" || len(run.Log) == 0 {
		t.Fatalf("failed run = %+v", run)
	}
	if m, _ := a.GetMigration(failSaved.ID); m.Status != "failed" {
		t.Fatalf("status after failure = %q", m.Status)
	}
}

// Live PostgreSQL/MySQL migration execute+verify+rollback, gated
// like the other live tests (no local servers in CI here; run with
// DBQB_LIVE_PG=1 / DBQB_LIVE_MYSQL=1 against a scratch server).
func TestLiveMigrationStudioPostgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	exerciseLiveMigration(t, "postgres", 5432)
}

func TestLiveMigrationStudioMySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	exerciseLiveMigration(t, "mysql", 3306)
}

func exerciseLiveMigration(t *testing.T, driver string, port int) {
	t.Helper()
	a := testApp(t)
	srcProfile := liveAppProfile(driver, port)
	srcProfile.Name = "live-mig-source"
	_, srcSession := liveConnect(t, a, srcProfile)
	tgtProfile := liveAppProfile(driver, port)
	tgtProfile.Name = "live-mig-target"
	_, tgtSession := liveConnect(t, a, tgtProfile)
	// Same database on both sides is not useful; this exercises
	// generate/validate against a live server and executes only
	// when source and target databases differ.
	if srcProfile.Database == tgtProfile.Database {
		t.Skip("live source/target share one database; point profiles at two scratch databases")
	}
	liveExec(t, a, srcSession, `CREATE TABLE mig_probe (id INTEGER PRIMARY KEY, note TEXT)`)
	defer liveExec(t, a, srcSession, `DROP TABLE IF EXISTS mig_probe`)
	saved, err := a.SaveMigrationPlan(model.GeneratePlanRequest{
		Source: model.CompareSide{Kind: "session", ID: srcSession},
		Target: model.CompareSide{Kind: "session", ID: tgtSession},
		Name:   "live probe",
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := a.ExecuteMigration(model.ExecuteMigrationRequest{
		MigrationID: saved.ID, SessionID: tgtSession, Direction: "up",
		ConfirmText: "live-mig-target", Checkpoint: true,
	})
	if err != nil || run.Status != "applied" {
		t.Fatalf("live execute: %+v %v", run, err)
	}
	down, err := a.ExecuteMigration(model.ExecuteMigrationRequest{
		MigrationID: saved.ID, SessionID: tgtSession, Direction: "down",
		ConfirmText: "live-mig-target",
	})
	if err != nil || down.Status != "rolled-back" {
		t.Fatalf("live rollback: %+v %v", down, err)
	}
}
