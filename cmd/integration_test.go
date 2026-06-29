package cmd

import (
	"testing"
	"time"

	"github.com/krishnakanthdev5/flakehunter/internal/parse"
	"github.com/krishnakanthdev5/flakehunter/internal/score"
	"github.com/krishnakanthdev5/flakehunter/internal/store"
)

var integrationNow = time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)

// TestIntegration_FlakeDetectionAndGating exercises the full milestone-3 flow:
//
//	ingest mixed.xml twice under same SHA
//	→ report shows flake
//	→ check sees real failure
//	→ quarantine add
//	→ check passes
func TestIntegration_FlakeDetectionAndGating(t *testing.T) {
	s, err := store.New(":memory:", store.FixedClock{T: integrationNow})
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer s.Close()

	// Parse mixed.xml — contains TestRace as both pass and fail in the same file.
	results, err := parse.ParseFile("../testdata/mixed.xml")
	if err != nil {
		t.Fatalf("parse mixed.xml: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("mixed.xml parsed to zero results")
	}

	// Ingest the same results twice under the same commit SHA (attempt 1 and 2).
	// This simulates a CI retry: both runs share one commit, so we have 2+ executions
	// needed to satisfy the detection query's execs >= 2 requirement.
	for attempt := 1; attempt <= 2; attempt++ {
		runID, err := s.InsertRun("sha-flake-001", "main", "", attempt)
		if err != nil {
			t.Fatalf("InsertRun attempt %d: %v", attempt, err)
		}
		for _, r := range results {
			testID, err := s.UpsertTest(r.Name)
			if err != nil {
				t.Fatalf("UpsertTest %q: %v", r.Name, err)
			}
			if err := s.InsertResult(runID, testID, r.Status, r.DurationMs, r.Message); err != nil {
				t.Fatalf("InsertResult %q status=%s: %v", r.Name, r.Status, err)
			}
		}
	}

	// Step 1: report must show the flake.
	t.Run("report shows flake", func(t *testing.T) {
		scored, err := score.Run(s.DB(), 30, integrationNow)
		if err != nil {
			t.Fatalf("score.Run: %v", err)
		}
		if len(scored) == 0 {
			t.Fatal("expected at least one flaky test; got none")
		}
		got := scored[0]
		if got.FlakyCommits == 0 {
			t.Errorf("FlakyCommits = 0, want > 0")
		}
		if got.FlakeScore <= 0 {
			t.Errorf("FlakeScore = %f, want > 0", got.FlakeScore)
		}
	})

	// Step 2: check must detect a real (non-quarantined) failure.
	t.Run("check exits 1 before quarantine", func(t *testing.T) {
		failures, err := realFailingTests(s, results)
		if err != nil {
			t.Fatalf("realFailingTests: %v", err)
		}
		if len(failures) == 0 {
			t.Fatal("expected non-quarantined failures before quarantine; got none")
		}
	})

	// Determine which test name the failing result carries.
	flakyName := "com.example.FlakyTest.TestRace"

	// Step 3: quarantine the flaky test.
	if err := s.QuarantineAdd(flakyName); err != nil {
		t.Fatalf("QuarantineAdd: %v", err)
	}

	// Step 4: check must now pass (all failures quarantined).
	t.Run("check exits 0 after quarantine", func(t *testing.T) {
		failures, err := realFailingTests(s, results)
		if err != nil {
			t.Fatalf("realFailingTests: %v", err)
		}
		if len(failures) != 0 {
			t.Fatalf("expected no real failures after quarantine; got: %v", failures)
		}
	})

	// Step 5: removing from quarantine restores the failure.
	t.Run("unquarantine restores failure", func(t *testing.T) {
		if err := s.QuarantineRemove(flakyName); err != nil {
			t.Fatalf("QuarantineRemove: %v", err)
		}
		failures, err := realFailingTests(s, results)
		if err != nil {
			t.Fatalf("realFailingTests: %v", err)
		}
		if len(failures) == 0 {
			t.Fatal("expected failure to reappear after unquarantine")
		}
	})
}

// TestCheck_NoFailures verifies check passes when the XML has no failures.
func TestCheck_NoFailures(t *testing.T) {
	s, err := store.New(":memory:", store.FixedClock{T: integrationNow})
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer s.Close()

	results, err := parse.ParseFile("../testdata/passing.xml")
	if err != nil {
		t.Fatalf("parse passing.xml: %v", err)
	}

	failures, err := realFailingTests(s, results)
	if err != nil {
		t.Fatalf("realFailingTests: %v", err)
	}
	if len(failures) != 0 {
		t.Fatalf("expected no failures from passing.xml; got: %v", failures)
	}
}
