package storage

// Studio Phases 9+10 storage (app.db v16): pipeline definitions +
// run history (with per-batch payloads for explicit retry) and test
// suites + run reports. Definitions are JSON; they reference
// connections by profile id/name only, never secrets. Batch
// payloads hold converted row values of a failed batch only, so an
// explicit user retry can re-insert exactly that batch; payloads
// are cleared on successful retry and never sent to the frontend.

import (
	"database/sql"
	"encoding/json"
	"strings"

	"dbquickbrowser/internal/model"
)

// --- Pipelines ---

func (s *Store) SavePipeline(p model.Pipeline) (model.Pipeline, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return model.Pipeline{}, model.NewError("invalid_pipeline", "Pipeline name is required", "", false)
	}
	def, err := json.Marshal(p)
	if err != nil {
		return model.Pipeline{}, err
	}
	if p.ID > 0 {
		p.UpdatedAt = nowStr()
		res, err := s.db.Exec(`UPDATE pipelines SET name = ?, definition_json = ?, updated_at = ? WHERE id = ?`,
			p.Name, string(def), p.UpdatedAt, p.ID)
		if err != nil {
			return model.Pipeline{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return model.Pipeline{}, model.NewError("pipeline_not_found", "Pipeline no longer exists", "", false)
		}
		return p, nil
	}
	p.CreatedAt = nowStr()
	p.UpdatedAt = p.CreatedAt
	def, _ = json.Marshal(p)
	res, err := s.db.Exec(`INSERT INTO pipelines(name, definition_json, created_at, updated_at) VALUES(?,?,?,?)`,
		p.Name, string(def), p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return model.Pipeline{}, err
	}
	p.ID, err = res.LastInsertId()
	return p, err
}

func scanPipeline(rows interface{ Scan(...any) error }) (model.Pipeline, error) {
	var id int64
	var def string
	if err := rows.Scan(&id, &def); err != nil {
		return model.Pipeline{}, err
	}
	var p model.Pipeline
	if err := json.Unmarshal([]byte(def), &p); err != nil {
		return model.Pipeline{}, err
	}
	p.ID = id
	if p.Mappings == nil {
		p.Mappings = []model.PipelineMapping{}
	}
	if p.Validations == nil {
		p.Validations = []model.ValidationRule{}
	}
	return p, nil
}

func (s *Store) ListPipelines() ([]model.Pipeline, error) {
	rows, err := s.db.Query(`SELECT id, definition_json FROM pipelines ORDER BY updated_at DESC, id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Pipeline{}
	for rows.Next() {
		p, err := scanPipeline(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPipeline(id int64) (model.Pipeline, error) {
	p, err := scanPipeline(s.db.QueryRow(`SELECT id, definition_json FROM pipelines WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return model.Pipeline{}, model.NewError("pipeline_not_found", "Pipeline no longer exists", "", false)
	}
	return p, err
}

func (s *Store) DeletePipeline(id int64) error {
	res, err := s.db.Exec(`DELETE FROM pipelines WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.NewError("pipeline_not_found", "Pipeline no longer exists", "", false)
	}
	return nil
}

// SavePipelineRun stores a finished run including batch payloads.
func (s *Store) SavePipelineRun(run model.PipelineRun) (model.PipelineRun, error) {
	data, err := json.Marshal(run)
	if err != nil {
		return run, err
	}
	// PayloadJSON is json:"-" on the model; store payloads alongside.
	payloads := make([]string, len(run.Batches))
	for i, b := range run.Batches {
		payloads[i] = b.PayloadJSON
	}
	payloadData, _ := json.Marshal(payloads)
	res, err := s.db.Exec(`INSERT INTO pipeline_runs(pipeline_id, pipeline_name, status, run_json, payloads_json, started_at)
		VALUES(?,?,?,?,?,?)`, run.PipelineID, run.Pipeline, run.Status, string(data), string(payloadData), run.StartedAt)
	if err != nil {
		return run, err
	}
	run.ID, err = res.LastInsertId()
	return run, err
}

func scanPipelineRun(rows interface{ Scan(...any) error }, withPayloads bool) (model.PipelineRun, error) {
	var id int64
	var data, payloadData string
	if err := rows.Scan(&id, &data, &payloadData); err != nil {
		return model.PipelineRun{}, err
	}
	var run model.PipelineRun
	if err := json.Unmarshal([]byte(data), &run); err != nil {
		return model.PipelineRun{}, err
	}
	run.ID = id
	if run.Batches == nil {
		run.Batches = []model.PipelineBatch{}
	}
	if withPayloads {
		var payloads []string
		_ = json.Unmarshal([]byte(payloadData), &payloads)
		for i := range run.Batches {
			if i < len(payloads) {
				run.Batches[i].PayloadJSON = payloads[i]
			}
		}
	}
	return run, nil
}

// ListPipelineRuns returns history without batch payloads.
func (s *Store) ListPipelineRuns(pipelineID int64, limit int) ([]model.PipelineRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, run_json, payloads_json FROM pipeline_runs
		WHERE (? = 0 OR pipeline_id = ?) ORDER BY id DESC LIMIT ?`, pipelineID, pipelineID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PipelineRun{}
	for rows.Next() {
		run, err := scanPipelineRun(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// GetPipelineRun returns one run with batch payloads (for retry).
func (s *Store) GetPipelineRun(id int64) (model.PipelineRun, error) {
	run, err := scanPipelineRun(s.db.QueryRow(
		`SELECT id, run_json, payloads_json FROM pipeline_runs WHERE id = ?`, id), true)
	if err == sql.ErrNoRows {
		return model.PipelineRun{}, model.NewError("pipeline_run_not_found", "Pipeline run no longer exists", "", false)
	}
	return run, err
}

// UpdatePipelineRun rewrites a run after an explicit batch retry.
func (s *Store) UpdatePipelineRun(run model.PipelineRun) error {
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	payloads := make([]string, len(run.Batches))
	for i, b := range run.Batches {
		payloads[i] = b.PayloadJSON
	}
	payloadData, _ := json.Marshal(payloads)
	_, err = s.db.Exec(`UPDATE pipeline_runs SET status = ?, run_json = ?, payloads_json = ? WHERE id = ?`,
		run.Status, string(data), string(payloadData), run.ID)
	return err
}

// --- Test suites ---

func (s *Store) SaveTestSuite(suite model.TestSuite) (model.TestSuite, error) {
	suite.Name = strings.TrimSpace(suite.Name)
	if suite.Name == "" {
		return model.TestSuite{}, model.NewError("invalid_suite", "Test suite name is required", "", false)
	}
	if suite.ID > 0 {
		suite.UpdatedAt = nowStr()
		def, err := json.Marshal(suite)
		if err != nil {
			return model.TestSuite{}, err
		}
		res, err := s.db.Exec(`UPDATE test_suites SET name = ?, definition_json = ?, updated_at = ? WHERE id = ?`,
			suite.Name, string(def), suite.UpdatedAt, suite.ID)
		if err != nil {
			return model.TestSuite{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return model.TestSuite{}, model.NewError("suite_not_found", "Test suite no longer exists", "", false)
		}
		return suite, nil
	}
	suite.CreatedAt = nowStr()
	suite.UpdatedAt = suite.CreatedAt
	def, err := json.Marshal(suite)
	if err != nil {
		return model.TestSuite{}, err
	}
	res, err := s.db.Exec(`INSERT INTO test_suites(name, definition_json, created_at, updated_at) VALUES(?,?,?,?)`,
		suite.Name, string(def), suite.CreatedAt, suite.UpdatedAt)
	if err != nil {
		return model.TestSuite{}, err
	}
	suite.ID, err = res.LastInsertId()
	return suite, err
}

func scanTestSuite(rows interface{ Scan(...any) error }) (model.TestSuite, error) {
	var id int64
	var def string
	if err := rows.Scan(&id, &def); err != nil {
		return model.TestSuite{}, err
	}
	var suite model.TestSuite
	if err := json.Unmarshal([]byte(def), &suite); err != nil {
		return model.TestSuite{}, err
	}
	suite.ID = id
	if suite.Tests == nil {
		suite.Tests = []model.TestCase{}
	}
	if suite.Seeds == nil {
		suite.Seeds = []model.SeedProfile{}
	}
	return suite, nil
}

func (s *Store) ListTestSuites() ([]model.TestSuite, error) {
	rows, err := s.db.Query(`SELECT id, definition_json FROM test_suites ORDER BY updated_at DESC, id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TestSuite{}
	for rows.Next() {
		suite, err := scanTestSuite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, suite)
	}
	return out, rows.Err()
}

func (s *Store) GetTestSuite(id int64) (model.TestSuite, error) {
	suite, err := scanTestSuite(s.db.QueryRow(`SELECT id, definition_json FROM test_suites WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return model.TestSuite{}, model.NewError("suite_not_found", "Test suite no longer exists", "", false)
	}
	return suite, err
}

func (s *Store) DeleteTestSuite(id int64) error {
	res, err := s.db.Exec(`DELETE FROM test_suites WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.NewError("suite_not_found", "Test suite no longer exists", "", false)
	}
	return nil
}

func (s *Store) SaveTestReport(report model.TestReport) (model.TestReport, error) {
	data, err := json.Marshal(report)
	if err != nil {
		return report, err
	}
	res, err := s.db.Exec(`INSERT INTO test_runs(suite_id, suite_name, report_json, started_at) VALUES(?,?,?,?)`,
		report.SuiteID, report.Suite, string(data), report.StartedAt)
	if err != nil {
		return report, err
	}
	report.ID, err = res.LastInsertId()
	return report, err
}

func (s *Store) ListTestReports(suiteID int64, limit int) ([]model.TestReport, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, report_json FROM test_runs
		WHERE (? = 0 OR suite_id = ?) ORDER BY id DESC LIMIT ?`, suiteID, suiteID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TestReport{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var report model.TestReport
		if err := json.Unmarshal([]byte(data), &report); err != nil {
			return nil, err
		}
		report.ID = id
		if report.Results == nil {
			report.Results = []model.TestCaseResult{}
		}
		out = append(out, report)
	}
	return out, rows.Err()
}
