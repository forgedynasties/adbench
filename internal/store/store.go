// Package store persists runs, results, metrics, samples, and crashes to a
// SQLite database using a pure-Go driver (no CGO), preserving the single static
// binary distribution.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/cd4li/adbench/internal/metrics"
	_ "modernc.org/sqlite"
)

// Store is a handle to the adbench results database.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the database at path and applies the schema.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// One writer at a time keeps concurrent device goroutines from tripping
	// SQLite's single-writer lock; WAL keeps reads non-blocking.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("set pragmas: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the underlying *sql.DB for read queries (reporting/diff).
func (s *Store) DB() *sql.DB { return s.db }

// UpsertBuild records a build id (with optional fingerprint), preserving the
// original first_seen.
func (s *Store) UpsertBuild(buildID, fingerprint string, now time.Time) error {
	_, err := s.db.Exec(`
		INSERT INTO builds(build_id, fingerprint, first_seen) VALUES(?, ?, ?)
		ON CONFLICT(build_id) DO UPDATE SET fingerprint=COALESCE(NULLIF(excluded.fingerprint,''), builds.fingerprint)`,
		buildID, fingerprint, now)
	return err
}

// UpsertDevice records a device by serial.
func (s *Store) UpsertDevice(serial, product, model string, now time.Time) error {
	_, err := s.db.Exec(`
		INSERT INTO devices(serial, product, model, first_seen) VALUES(?, ?, ?, ?)
		ON CONFLICT(serial) DO UPDATE SET product=excluded.product, model=excluded.model`,
		serial, product, model, now)
	return err
}

// StartRun creates a run row in the "running" state and returns its id.
func (s *Store) StartRun(buildID, serial, suite string, started time.Time) (int64, error) {
	res, err := s.db.Exec(`
		INSERT INTO runs(build_id, device_serial, suite, started, status)
		VALUES(?, ?, ?, ?, 'running')`,
		buildID, serial, suite, started)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// FinishRun marks a run finished with a terminal status.
func (s *Store) FinishRun(runID int64, finished time.Time, status string) error {
	_, err := s.db.Exec(`UPDATE runs SET finished=?, status=? WHERE id=?`, finished, status, runID)
	return err
}

// ResultRecord is a single test's outcome to persist under a run.
type ResultRecord struct {
	TestType string
	Label    string
	Status   string // pass | fail
	Err      string
	Sample   metrics.Sample
}

// SaveResult writes a result row plus its metrics, samples, and crashes in one
// transaction.
func (s *Store) SaveResult(runID int64, r ResultRecord) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	metricsJSON, _ := json.Marshal(r.Sample.Metrics)
	res, err := tx.Exec(`
		INSERT INTO results(run_id, test_type, label, status, error, metrics_json)
		VALUES(?, ?, ?, ?, ?, ?)`,
		runID, r.TestType, r.Label, r.Status, r.Err, string(metricsJSON))
	if err != nil {
		return err
	}
	resultID, err := res.LastInsertId()
	if err != nil {
		return err
	}

	for _, m := range r.Sample.Metrics {
		if _, err := tx.Exec(`INSERT INTO metrics(result_id, name, value, unit) VALUES(?, ?, ?, ?)`,
			resultID, m.Name, m.Value, m.Unit); err != nil {
			return err
		}
	}
	for _, p := range r.Sample.Series {
		if _, err := tx.Exec(`INSERT INTO samples(result_id, ts, name, value) VALUES(?, ?, ?, ?)`,
			resultID, p.TS, p.Name, p.Value); err != nil {
			return err
		}
	}
	for _, c := range r.Sample.Crashes {
		if _, err := tx.Exec(`
			INSERT INTO crashes(run_id, package, seed, kind, ts, stacktrace, logcat)
			VALUES(?, ?, ?, ?, ?, ?, ?)`,
			runID, c.Package, c.Seed, c.Kind, c.TS, c.Stacktrace, c.Logcat); err != nil {
			return err
		}
	}
	return tx.Commit()
}
