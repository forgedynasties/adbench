package store

// schema is applied idempotently on Open. Kept simple and additive; there is no
// migration framework yet because the tool owns its own database file.
const schema = `
CREATE TABLE IF NOT EXISTS builds (
    build_id    TEXT PRIMARY KEY,
    fingerprint TEXT,
    first_seen  DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS devices (
    serial     TEXT PRIMARY KEY,
    product    TEXT,
    model      TEXT,
    first_seen DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS runs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    build_id      TEXT NOT NULL REFERENCES builds(build_id),
    device_serial TEXT NOT NULL REFERENCES devices(serial),
    suite         TEXT NOT NULL,
    started       DATETIME NOT NULL,
    finished      DATETIME,
    status        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_runs_build  ON runs(build_id);
CREATE INDEX IF NOT EXISTS idx_runs_device ON runs(device_serial);

CREATE TABLE IF NOT EXISTS results (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id       INTEGER NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    test_type    TEXT NOT NULL,
    label        TEXT NOT NULL,
    status       TEXT NOT NULL,
    error        TEXT,
    metrics_json TEXT
);
CREATE INDEX IF NOT EXISTS idx_results_run ON results(run_id);

CREATE TABLE IF NOT EXISTS metrics (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    result_id INTEGER NOT NULL REFERENCES results(id) ON DELETE CASCADE,
    name      TEXT NOT NULL,
    value     REAL NOT NULL,
    unit      TEXT
);
CREATE INDEX IF NOT EXISTS idx_metrics_result ON metrics(result_id);
CREATE INDEX IF NOT EXISTS idx_metrics_name   ON metrics(name);

CREATE TABLE IF NOT EXISTS samples (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    result_id INTEGER NOT NULL REFERENCES results(id) ON DELETE CASCADE,
    ts        DATETIME NOT NULL,
    name      TEXT NOT NULL,
    value     REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_samples_result ON samples(result_id);

CREATE TABLE IF NOT EXISTS crashes (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id     INTEGER NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    package    TEXT NOT NULL,
    seed       INTEGER,
    kind       TEXT NOT NULL,
    ts         DATETIME NOT NULL,
    stacktrace TEXT,
    logcat     TEXT
);
CREATE INDEX IF NOT EXISTS idx_crashes_run ON crashes(run_id);
`
