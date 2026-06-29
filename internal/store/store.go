package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Clock allows injecting a deterministic time source in tests.
type Clock interface {
	Now() time.Time
}

// RealClock uses the system clock.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().UTC() }

// FixedClock always returns the same time — for tests.
type FixedClock struct{ T time.Time }

func (f FixedClock) Now() time.Time { return f.T }

// Store wraps an SQLite database and exposes all FlakeHunter persistence operations.
type Store struct {
	db    *sql.DB
	clock Clock
}

const schema = `
CREATE TABLE IF NOT EXISTS tests (
  id             INTEGER PRIMARY KEY,
  name           TEXT NOT NULL UNIQUE,
  quarantined_at DATETIME,
  first_seen     DATETIME NOT NULL,
  last_seen      DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS runs (
  id         INTEGER PRIMARY KEY,
  commit_sha TEXT NOT NULL,
  branch     TEXT,
  ci_url     TEXT,
  attempt    INTEGER NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_runs_commit ON runs(commit_sha);

CREATE TABLE IF NOT EXISTS results (
  id          INTEGER PRIMARY KEY,
  run_id      INTEGER NOT NULL REFERENCES runs(id),
  test_id     INTEGER NOT NULL REFERENCES tests(id),
  status      TEXT NOT NULL CHECK(status IN ('pass','fail','error','skip')),
  duration_ms INTEGER,
  message     TEXT,
  created_at  DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_results_test ON results(test_id);
`

// New opens (or creates) the SQLite database at path and applies the schema.
// Pass ":memory:" for an in-memory database (tests).
func New(path string, clock Clock) (*Store, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	// SQLite performs best with a single writer connection.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure db: %w", err)
	}

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}

	if clock == nil {
		clock = RealClock{}
	}

	return &Store{db: db, clock: clock}, nil
}

// Close releases the database connection.
func (s *Store) Close() error { return s.db.Close() }

// DB returns the underlying *sql.DB for packages that run their own queries.
func (s *Store) DB() *sql.DB { return s.db }

// UpsertTest inserts a test by name if it does not exist, then returns its ID.
// Updates last_seen on every call.
func (s *Store) UpsertTest(name string) (int64, error) {
	now := s.clock.Now()

	_, err := s.db.Exec(`
		INSERT INTO tests (name, first_seen, last_seen)
		VALUES (?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET last_seen = excluded.last_seen
	`, name, now, now)
	if err != nil {
		return 0, fmt.Errorf("upsert test %q: %w", name, err)
	}

	var id int64
	err = s.db.QueryRow(`SELECT id FROM tests WHERE name = ?`, name).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("fetch test id for %q: %w", name, err)
	}
	return id, nil
}

// InsertRun creates a new run record and returns its ID.
func (s *Store) InsertRun(commitSHA, branch, ciURL string, attempt int) (int64, error) {
	now := s.clock.Now()
	res, err := s.db.Exec(`
		INSERT INTO runs (commit_sha, branch, ci_url, attempt, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, commitSHA, nullString(branch), nullString(ciURL), attempt, now)
	if err != nil {
		return 0, fmt.Errorf("insert run: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("last insert id: %w", err)
	}
	return id, nil
}

// InsertResult stores a single test case outcome.
func (s *Store) InsertResult(runID, testID int64, status string, durationMs int64, message string) error {
	now := s.clock.Now()
	_, err := s.db.Exec(`
		INSERT INTO results (run_id, test_id, status, duration_ms, message, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, runID, testID, status, durationMs, nullString(message), now)
	if err != nil {
		return fmt.Errorf("insert result: %w", err)
	}
	return nil
}

// QuarantineAdd marks a test as quarantined by name.
func (s *Store) QuarantineAdd(name string) error {
	now := s.clock.Now()
	res, err := s.db.Exec(`UPDATE tests SET quarantined_at = ? WHERE name = ?`, now, name)
	if err != nil {
		return fmt.Errorf("quarantine add %q: %w", name, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("test not found: %q", name)
	}
	return nil
}

// QuarantineRemove clears the quarantine flag for a test.
func (s *Store) QuarantineRemove(name string) error {
	res, err := s.db.Exec(`UPDATE tests SET quarantined_at = NULL WHERE name = ?`, name)
	if err != nil {
		return fmt.Errorf("quarantine remove %q: %w", name, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("test not found: %q", name)
	}
	return nil
}

// QuarantinedTest is a row from the quarantine list.
type QuarantinedTest struct {
	Name          string
	QuarantinedAt time.Time
}

// QuarantineList returns all currently quarantined tests.
func (s *Store) QuarantineList() ([]QuarantinedTest, error) {
	rows, err := s.db.Query(`
		SELECT name, quarantined_at FROM tests
		WHERE quarantined_at IS NOT NULL
		ORDER BY quarantined_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("quarantine list: %w", err)
	}
	defer rows.Close()

	var out []QuarantinedTest
	for rows.Next() {
		var qt QuarantinedTest
		if err := rows.Scan(&qt.Name, &qt.QuarantinedAt); err != nil {
			return nil, err
		}
		out = append(out, qt)
	}
	return out, rows.Err()
}

// IsQuarantined reports whether the named test is currently quarantined.
func (s *Store) IsQuarantined(name string) (bool, error) {
	var q sql.NullTime
	err := s.db.QueryRow(`SELECT quarantined_at FROM tests WHERE name = ?`, name).Scan(&q)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return q.Valid, nil
}

// TrendPoint is the count of distinct flipping commit+test pairs for one calendar day.
type TrendPoint struct {
	Date      string `json:"date"`
	FlipCount int    `json:"flip_count"`
}

// TrendData returns daily flip counts from cutoff to now, ordered oldest-first.
func (s *Store) TrendData(cutoff time.Time) ([]TrendPoint, error) {
	rows, err := s.db.Query(`
		WITH per_commit AS (
		  SELECT
		    substr(runs.created_at, 1, 10) AS day,
		    r.test_id,
		    runs.commit_sha,
		    SUM(CASE WHEN r.status = 'pass'            THEN 1 ELSE 0 END) AS passes,
		    SUM(CASE WHEN r.status IN ('fail','error') THEN 1 ELSE 0 END) AS fails,
		    COUNT(*) AS execs
		  FROM results r
		  JOIN runs ON runs.id = r.run_id
		  WHERE runs.created_at >= ?
		  GROUP BY day, r.test_id, runs.commit_sha
		)
		SELECT day, COUNT(*) AS flip_count
		FROM per_commit
		WHERE execs >= 2 AND passes > 0 AND fails > 0
		GROUP BY day
		ORDER BY day ASC
	`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("trend query: %w", err)
	}
	defer rows.Close()

	var out []TrendPoint
	for rows.Next() {
		var tp TrendPoint
		if err := rows.Scan(&tp.Date, &tp.FlipCount); err != nil {
			return nil, err
		}
		out = append(out, tp)
	}
	return out, rows.Err()
}

// FlipEvent is one commit's aggregated outcome for a specific test.
type FlipEvent struct {
	CommitSHA string `json:"commit_sha"`
	Branch    string `json:"branch"`
	Date      string `json:"date"`
	Passes    int    `json:"passes"`
	Fails     int    `json:"fails"`
	Execs     int    `json:"execs"`
	Flipped   bool   `json:"flipped"`
}

// TestHistory returns per-commit flip events for the named test from cutoff to now.
func (s *Store) TestHistory(name string, cutoff time.Time) ([]FlipEvent, error) {
	rows, err := s.db.Query(`
		SELECT
		  runs.commit_sha,
		  COALESCE(runs.branch, '')              AS branch,
		  substr(MAX(runs.created_at), 1, 10)    AS run_date,
		  SUM(CASE WHEN r.status = 'pass'            THEN 1 ELSE 0 END) AS passes,
		  SUM(CASE WHEN r.status IN ('fail','error') THEN 1 ELSE 0 END) AS fails,
		  COUNT(*)                                AS execs
		FROM results r
		JOIN runs  ON runs.id  = r.run_id
		JOIN tests t  ON t.id  = r.test_id
		WHERE t.name = ? AND runs.created_at >= ?
		GROUP BY runs.commit_sha
		ORDER BY run_date DESC
		LIMIT 50
	`, name, cutoff)
	if err != nil {
		return nil, fmt.Errorf("history query: %w", err)
	}
	defer rows.Close()

	var out []FlipEvent
	for rows.Next() {
		var fe FlipEvent
		if err := rows.Scan(
			&fe.CommitSHA, &fe.Branch, &fe.Date,
			&fe.Passes, &fe.Fails, &fe.Execs,
		); err != nil {
			return nil, err
		}
		fe.Flipped = fe.Execs >= 2 && fe.Passes > 0 && fe.Fails > 0
		out = append(out, fe)
	}
	return out, rows.Err()
}

func nullString(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
