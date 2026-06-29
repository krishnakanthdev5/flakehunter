package score

import (
	"testing"
	"time"

	"github.com/krishnakanthdev5/flakehunter/internal/store"
)

var fixedNow = time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)

// seed inserts a run + result into s with the given params.
func seed(t *testing.T, s *store.Store, testName, commitSHA, status string) {
	t.Helper()
	testID, err := s.UpsertTest(testName)
	if err != nil {
		t.Fatalf("UpsertTest: %v", err)
	}
	runID, err := s.InsertRun(commitSHA, "main", "", 1)
	if err != nil {
		t.Fatalf("InsertRun: %v", err)
	}
	if err := s.InsertResult(runID, testID, status, 100, ""); err != nil {
		t.Fatalf("InsertResult: %v", err)
	}
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.New(":memory:", store.FixedClock{T: fixedNow})
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestRun(t *testing.T) {
	tests := []struct {
		name  string
		setup func(s *store.Store)
		days  int
		now   time.Time
		want  []ScoredTest
	}{
		{
			name: "single flaky commit: pass then fail same SHA",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestFlaky", "sha1", "pass")
				seed(t, s, "pkg.TestFlaky", "sha1", "fail")
			},
			days: 30,
			now:  fixedNow,
			want: []ScoredTest{
				{Name: "pkg.TestFlaky", CheckableCommits: 1, FlakyCommits: 1, FlakeScore: 1.0},
			},
		},
		{
			name: "only pass runs on same SHA — not flaky",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestStable", "sha1", "pass")
				seed(t, s, "pkg.TestStable", "sha1", "pass")
			},
			days: 30,
			now:  fixedNow,
			want: nil,
		},
		{
			name: "only one execution per commit — not checkable",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestRare", "sha1", "pass")
				seed(t, s, "pkg.TestRare", "sha2", "fail")
			},
			days: 30,
			now:  fixedNow,
			want: nil,
		},
		{
			name: "error counts as failure for flake detection",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestPanic", "sha1", "pass")
				seed(t, s, "pkg.TestPanic", "sha1", "error")
			},
			days: 30,
			now:  fixedNow,
			want: []ScoredTest{
				{Name: "pkg.TestPanic", CheckableCommits: 1, FlakyCommits: 1, FlakeScore: 1.0},
			},
		},
		{
			name: "skip does not count as pass or fail",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestSkipped", "sha1", "pass")
				seed(t, s, "pkg.TestSkipped", "sha1", "skip")
			},
			days: 30,
			now:  fixedNow,
			// only 1 pass + 1 skip; passes=1, fails=0 → not flipped
			want: nil,
		},
		{
			name: "partial flakiness: 1 of 2 checkable commits flipped → score 0.5",
			setup: func(s *store.Store) {
				// sha1: pass + fail → flipped
				seed(t, s, "pkg.TestPartial", "sha1", "pass")
				seed(t, s, "pkg.TestPartial", "sha1", "fail")
				// sha2: pass + pass → not flipped
				seed(t, s, "pkg.TestPartial", "sha2", "pass")
				seed(t, s, "pkg.TestPartial", "sha2", "pass")
			},
			days: 30,
			now:  fixedNow,
			want: []ScoredTest{
				{Name: "pkg.TestPartial", CheckableCommits: 2, FlakyCommits: 1, FlakeScore: 0.5},
			},
		},
		{
			name: "data outside window excluded",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestOld", "sha1", "pass")
				seed(t, s, "pkg.TestOld", "sha1", "fail")
			},
			days: 30,
			// query window is now-30d; data was seeded at fixedNow but we query from far future
			now: fixedNow.AddDate(0, 0, 31),
			// fixedNow is exactly 31 days before this now, so cutoff = now-30d = fixedNow+1d
			// data at fixedNow is before cutoff → excluded
			want: nil,
		},
		{
			name: "results ranked by flake_score descending",
			setup: func(s *store.Store) {
				// TestAlways flips every commit (sha1, sha2) → score 1.0
				seed(t, s, "pkg.TestAlways", "sha1", "pass")
				seed(t, s, "pkg.TestAlways", "sha1", "fail")
				seed(t, s, "pkg.TestAlways", "sha2", "pass")
				seed(t, s, "pkg.TestAlways", "sha2", "fail")
				// TestSometimes flips 1 of 2 commits → score 0.5
				seed(t, s, "pkg.TestSometimes", "sha1", "pass")
				seed(t, s, "pkg.TestSometimes", "sha1", "fail")
				seed(t, s, "pkg.TestSometimes", "sha2", "pass")
				seed(t, s, "pkg.TestSometimes", "sha2", "pass")
			},
			days: 30,
			now:  fixedNow,
			want: []ScoredTest{
				{Name: "pkg.TestAlways", CheckableCommits: 2, FlakyCommits: 2, FlakeScore: 1.0},
				{Name: "pkg.TestSometimes", CheckableCommits: 2, FlakyCommits: 1, FlakeScore: 0.5},
			},
		},
		{
			name: "quarantined test is reflected in result",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestQuarantined", "sha1", "pass")
				seed(t, s, "pkg.TestQuarantined", "sha1", "fail")
				if err := s.QuarantineAdd("pkg.TestQuarantined"); err != nil {
					t.Fatalf("QuarantineAdd: %v", err)
				}
			},
			days: 30,
			now:  fixedNow,
			want: []ScoredTest{
				{Name: "pkg.TestQuarantined", CheckableCommits: 1, FlakyCommits: 1, FlakeScore: 1.0, Quarantined: true},
			},
		},
		{
			name: "auto-quarantine flagged when score > 0.10 and flips >= 3",
			setup: func(s *store.Store) {
				for _, sha := range []string{"sha1", "sha2", "sha3"} {
					seed(t, s, "pkg.TestAutoQ", sha, "pass")
					seed(t, s, "pkg.TestAutoQ", sha, "fail")
				}
			},
			days: 30,
			now:  fixedNow,
			want: []ScoredTest{
				{Name: "pkg.TestAutoQ", CheckableCommits: 3, FlakyCommits: 3, FlakeScore: 1.0, AutoQuarantine: true},
			},
		},
		{
			name: "auto-quarantine not triggered when flips < 3",
			setup: func(s *store.Store) {
				seed(t, s, "pkg.TestLowFlip", "sha1", "pass")
				seed(t, s, "pkg.TestLowFlip", "sha1", "fail")
			},
			days: 30,
			now:  fixedNow,
			want: []ScoredTest{
				// score=1.0 > 0.10 but flips=1 < 3 → no auto-quarantine
				{Name: "pkg.TestLowFlip", CheckableCommits: 1, FlakyCommits: 1, FlakeScore: 1.0, AutoQuarantine: false},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newStore(t)
			tt.setup(s)

			got, err := Run(s.DB(), tt.days, tt.now)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("len(results) = %d, want %d\ngot:  %+v\nwant: %+v",
					len(got), len(tt.want), got, tt.want)
			}
			for i, w := range tt.want {
				g := got[i]
				if g.Name != w.Name {
					t.Errorf("[%d] Name = %q, want %q", i, g.Name, w.Name)
				}
				if g.CheckableCommits != w.CheckableCommits {
					t.Errorf("[%d] CheckableCommits = %d, want %d", i, g.CheckableCommits, w.CheckableCommits)
				}
				if g.FlakyCommits != w.FlakyCommits {
					t.Errorf("[%d] FlakyCommits = %d, want %d", i, g.FlakyCommits, w.FlakyCommits)
				}
				if g.FlakeScore != w.FlakeScore {
					t.Errorf("[%d] FlakeScore = %v, want %v", i, g.FlakeScore, w.FlakeScore)
				}
				if g.Quarantined != w.Quarantined {
					t.Errorf("[%d] Quarantined = %v, want %v", i, g.Quarantined, w.Quarantined)
				}
				if g.AutoQuarantine != w.AutoQuarantine {
					t.Errorf("[%d] AutoQuarantine = %v, want %v", i, g.AutoQuarantine, w.AutoQuarantine)
				}
			}
		})
	}
}
