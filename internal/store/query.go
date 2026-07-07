package store

import (
	"database/sql"
	"time"

	"github.com/cd4li/adbench/internal/metrics"
)

// RunView is a fully-loaded run for reporting.
type RunView struct {
	RunID    int64           `json:"run_id"`
	BuildID  string          `json:"build_id"`
	Serial   string          `json:"serial"`
	Product  string          `json:"product"`
	Model    string          `json:"model"`
	Suite    string          `json:"suite"`
	Started  time.Time       `json:"started"`
	Finished *time.Time      `json:"finished,omitempty"`
	Status   string          `json:"status"`
	Results  []ResultView    `json:"results"`
	Crashes  []metrics.Crash `json:"crashes,omitempty"`
}

// ResultView is one test's stored result with its scalar metrics.
type ResultView struct {
	TestType string           `json:"test_type"`
	Label    string           `json:"label"`
	Status   string           `json:"status"`
	Err      string           `json:"error,omitempty"`
	Metrics  []metrics.Metric `json:"metrics"`
}

// ListBuilds returns known build ids, most-recently-seen first.
func (s *Store) ListBuilds() ([]string, error) {
	rows, err := s.db.Query(`SELECT build_id FROM builds ORDER BY first_seen DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// LatestRunsForBuild returns the most recent run per device for a build.
func (s *Store) LatestRunsForBuild(buildID string) ([]RunView, error) {
	rows, err := s.db.Query(`
		SELECT r.id, r.build_id, r.device_serial, d.product, d.model, r.suite,
		       r.started, r.finished, r.status
		FROM runs r
		JOIN devices d ON d.serial = r.device_serial
		WHERE r.build_id = ?
		  AND r.id = (SELECT MAX(id) FROM runs r2
		              WHERE r2.device_serial = r.device_serial AND r2.build_id = r.build_id)
		ORDER BY r.device_serial`, buildID)
	if err != nil {
		return nil, err
	}
	views, err := scanRuns(rows)
	if err != nil {
		return nil, err
	}
	for i := range views {
		if err := s.loadRunDetail(&views[i]); err != nil {
			return nil, err
		}
	}
	return views, nil
}

// GetRun loads a single run by id.
func (s *Store) GetRun(runID int64) (*RunView, error) {
	rows, err := s.db.Query(`
		SELECT r.id, r.build_id, r.device_serial, d.product, d.model, r.suite,
		       r.started, r.finished, r.status
		FROM runs r JOIN devices d ON d.serial = r.device_serial
		WHERE r.id = ?`, runID)
	if err != nil {
		return nil, err
	}
	views, err := scanRuns(rows)
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, sql.ErrNoRows
	}
	if err := s.loadRunDetail(&views[0]); err != nil {
		return nil, err
	}
	return &views[0], nil
}

func scanRuns(rows *sql.Rows) ([]RunView, error) {
	defer rows.Close()
	var out []RunView
	for rows.Next() {
		var (
			v        RunView
			finished sql.NullTime
		)
		if err := rows.Scan(&v.RunID, &v.BuildID, &v.Serial, &v.Product, &v.Model,
			&v.Suite, &v.Started, &finished, &v.Status); err != nil {
			return nil, err
		}
		if finished.Valid {
			v.Finished = &finished.Time
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// loadRunDetail populates Results (with metrics) and Crashes for a run.
func (s *Store) loadRunDetail(v *RunView) error {
	resRows, err := s.db.Query(`
		SELECT id, test_type, label, status, COALESCE(error,'')
		FROM results WHERE run_id = ? ORDER BY id`, v.RunID)
	if err != nil {
		return err
	}
	type resRow struct {
		id int64
		rv ResultView
	}
	var results []resRow
	for resRows.Next() {
		var rr resRow
		if err := resRows.Scan(&rr.id, &rr.rv.TestType, &rr.rv.Label, &rr.rv.Status, &rr.rv.Err); err != nil {
			resRows.Close()
			return err
		}
		results = append(results, rr)
	}
	resRows.Close()

	for i := range results {
		mRows, err := s.db.Query(`SELECT name, value, COALESCE(unit,'') FROM metrics WHERE result_id = ? ORDER BY name`, results[i].id)
		if err != nil {
			return err
		}
		for mRows.Next() {
			var m metrics.Metric
			if err := mRows.Scan(&m.Name, &m.Value, &m.Unit); err != nil {
				mRows.Close()
				return err
			}
			results[i].rv.Metrics = append(results[i].rv.Metrics, m)
		}
		mRows.Close()
		v.Results = append(v.Results, results[i].rv)
	}

	cRows, err := s.db.Query(`
		SELECT package, seed, kind, ts, COALESCE(stacktrace,''), COALESCE(logcat,'')
		FROM crashes WHERE run_id = ? ORDER BY ts`, v.RunID)
	if err != nil {
		return err
	}
	defer cRows.Close()
	for cRows.Next() {
		var c metrics.Crash
		if err := cRows.Scan(&c.Package, &c.Seed, &c.Kind, &c.TS, &c.Stacktrace, &c.Logcat); err != nil {
			return err
		}
		v.Crashes = append(v.Crashes, c)
	}
	return cRows.Err()
}

// MetricPoint pairs a metric value with its owning device.
type MetricPoint struct {
	Serial string
	Value  float64
	Unit   string
}

// MetricsForBuild returns, for the latest run per device of a build, a map of
// metric name -> per-device values. Used by the diff engine.
func (s *Store) MetricsForBuild(buildID string) (map[string][]MetricPoint, error) {
	runs, err := s.LatestRunsForBuild(buildID)
	if err != nil {
		return nil, err
	}
	out := map[string][]MetricPoint{}
	for _, r := range runs {
		for _, res := range r.Results {
			for _, m := range res.Metrics {
				out[m.Name] = append(out[m.Name], MetricPoint{Serial: r.Serial, Value: m.Value, Unit: m.Unit})
			}
		}
	}
	return out, nil
}
