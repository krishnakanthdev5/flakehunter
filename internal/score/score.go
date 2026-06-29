package score

import (
	"database/sql"
	"fmt"
	"time"
)

const AutoQuarantineMinScore = 0.10
const AutoQuarantineMinFlips = 3

// ScoredTest is one row produced by the flake detection query.
type ScoredTest struct {
	Name             string  `json:"name"`
	CheckableCommits int     `json:"checkable_commits"`
	FlakyCommits     int     `json:"flaky_commits"`
	FlakeScore       float64 `json:"flake_score"`
	Quarantined      bool    `json:"quarantined"`
	AutoQuarantine   bool    `json:"auto_quarantine"`
}

// detection query: same-commit pass/fail disagreement over the given window.
// Uses a parameterized cutoff instead of datetime('now') so tests are deterministic.
const detectionQuery = `
WITH per_commit AS (
  SELECT
    r.test_id,
    runs.commit_sha,
    COUNT(*) AS execs,
    SUM(CASE WHEN r.status = 'pass'            THEN 1 ELSE 0 END) AS passes,
    SUM(CASE WHEN r.status IN ('fail','error') THEN 1 ELSE 0 END) AS fails
  FROM results r
  JOIN runs ON runs.id = r.run_id
  WHERE runs.created_at >= ?
  GROUP BY r.test_id, runs.commit_sha
),
checkable AS (
  SELECT test_id,
         (passes > 0 AND fails > 0) AS flipped
  FROM per_commit
  WHERE execs >= 2
)
SELECT
  t.name,
  t.quarantined_at IS NOT NULL          AS quarantined,
  COUNT(*)                              AS checkable_commits,
  SUM(c.flipped)                        AS flaky_commits,
  ROUND(1.0 * SUM(c.flipped) / COUNT(*), 3) AS flake_score
FROM checkable c
JOIN tests t ON t.id = c.test_id
GROUP BY c.test_id, t.name
HAVING flaky_commits > 0
ORDER BY flake_score DESC
`

// Run executes the flake detection query over the past [days] days from [now].
func Run(db *sql.DB, days int, now time.Time) ([]ScoredTest, error) {
	cutoff := now.AddDate(0, 0, -days)
	rows, err := db.Query(detectionQuery, cutoff)
	if err != nil {
		return nil, fmt.Errorf("score query: %w", err)
	}
	defer rows.Close()

	var out []ScoredTest
	for rows.Next() {
		var st ScoredTest
		var quarantined int
		if err := rows.Scan(
			&st.Name, &quarantined,
			&st.CheckableCommits, &st.FlakyCommits, &st.FlakeScore,
		); err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		st.Quarantined = quarantined != 0
		st.AutoQuarantine = !st.Quarantined &&
			st.FlakeScore > AutoQuarantineMinScore &&
			st.FlakyCommits >= AutoQuarantineMinFlips
		out = append(out, st)
	}
	return out, rows.Err()
}
