package store

import (
	"testing"
	"time"
)

var fixedNow = time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(":memory:", FixedClock{T: fixedNow})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestUpsertTest(t *testing.T) {
	s := newTestStore(t)

	tests := []struct {
		name       string
		testName   string
		wantNewID  bool // first insert should return a fresh positive ID
		wantSameID int64
	}{
		{name: "insert new", testName: "pkg.TestFoo", wantNewID: true},
		{name: "same name returns same id", testName: "pkg.TestFoo", wantNewID: false},
		{name: "different name gets different id", testName: "pkg.TestBar", wantNewID: true},
	}

	seen := map[string]int64{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := s.UpsertTest(tt.testName)
			if err != nil {
				t.Fatalf("UpsertTest: %v", err)
			}
			if id <= 0 {
				t.Fatalf("expected positive id, got %d", id)
			}
			if prev, ok := seen[tt.testName]; ok {
				if id != prev {
					t.Errorf("UpsertTest(%q) = %d, want stable id %d", tt.testName, id, prev)
				}
			}
			seen[tt.testName] = id
		})
	}

	// Verify the two distinct names got distinct IDs.
	if seen["pkg.TestFoo"] == seen["pkg.TestBar"] {
		t.Error("distinct test names should have distinct IDs")
	}
}

func TestInsertRun(t *testing.T) {
	s := newTestStore(t)

	tests := []struct {
		name      string
		commitSHA string
		branch    string
		ciURL     string
		attempt   int
	}{
		{name: "full fields", commitSHA: "abc123", branch: "main", ciURL: "https://ci.example.com/1", attempt: 1},
		{name: "empty optional fields", commitSHA: "def456", branch: "", ciURL: "", attempt: 1},
		{name: "second attempt", commitSHA: "abc123", branch: "main", ciURL: "", attempt: 2},
	}

	prevID := int64(0)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := s.InsertRun(tt.commitSHA, tt.branch, tt.ciURL, tt.attempt)
			if err != nil {
				t.Fatalf("InsertRun: %v", err)
			}
			if id <= prevID {
				t.Errorf("expected id > %d, got %d", prevID, id)
			}
			prevID = id
		})
	}
}

func TestInsertResult(t *testing.T) {
	s := newTestStore(t)

	testID, err := s.UpsertTest("pkg.TestFlaky")
	if err != nil {
		t.Fatalf("UpsertTest: %v", err)
	}
	runID, err := s.InsertRun("sha1", "main", "", 1)
	if err != nil {
		t.Fatalf("InsertRun: %v", err)
	}

	tests := []struct {
		name       string
		status     string
		durationMs int64
		message    string
		wantErr    bool
	}{
		{name: "pass", status: "pass", durationMs: 100},
		{name: "fail", status: "fail", durationMs: 50, message: "assertion failed"},
		{name: "error", status: "error", durationMs: 10, message: "panic"},
		{name: "skip", status: "skip", durationMs: 0},
		{name: "invalid status", status: "unknown", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.InsertResult(runID, testID, tt.status, tt.durationMs, tt.message)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("InsertResult: %v", err)
			}
		})
	}
}

func TestQuarantine(t *testing.T) {
	s := newTestStore(t)

	// Insert a test first.
	if _, err := s.UpsertTest("pkg.TestFlaky"); err != nil {
		t.Fatalf("UpsertTest: %v", err)
	}

	t.Run("not quarantined initially", func(t *testing.T) {
		q, err := s.IsQuarantined("pkg.TestFlaky")
		if err != nil {
			t.Fatalf("IsQuarantined: %v", err)
		}
		if q {
			t.Error("expected not quarantined")
		}
	})

	t.Run("add quarantine", func(t *testing.T) {
		if err := s.QuarantineAdd("pkg.TestFlaky"); err != nil {
			t.Fatalf("QuarantineAdd: %v", err)
		}
		q, err := s.IsQuarantined("pkg.TestFlaky")
		if err != nil {
			t.Fatalf("IsQuarantined: %v", err)
		}
		if !q {
			t.Error("expected quarantined after add")
		}
	})

	t.Run("list shows quarantined test", func(t *testing.T) {
		list, err := s.QuarantineList()
		if err != nil {
			t.Fatalf("QuarantineList: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("expected 1 quarantined test, got %d", len(list))
		}
		if list[0].Name != "pkg.TestFlaky" {
			t.Errorf("Name = %q, want %q", list[0].Name, "pkg.TestFlaky")
		}
	})

	t.Run("remove quarantine", func(t *testing.T) {
		if err := s.QuarantineRemove("pkg.TestFlaky"); err != nil {
			t.Fatalf("QuarantineRemove: %v", err)
		}
		q, err := s.IsQuarantined("pkg.TestFlaky")
		if err != nil {
			t.Fatalf("IsQuarantined: %v", err)
		}
		if q {
			t.Error("expected not quarantined after remove")
		}
	})

	t.Run("quarantine unknown test returns error", func(t *testing.T) {
		if err := s.QuarantineAdd("pkg.DoesNotExist"); err == nil {
			t.Fatal("expected error for unknown test")
		}
	})

	t.Run("remove unknown test returns error", func(t *testing.T) {
		if err := s.QuarantineRemove("pkg.DoesNotExist"); err == nil {
			t.Fatal("expected error for unknown test")
		}
	})

	t.Run("unknown test is not quarantined", func(t *testing.T) {
		q, err := s.IsQuarantined("pkg.Ghost")
		if err != nil {
			t.Fatalf("IsQuarantined: %v", err)
		}
		if q {
			t.Error("unknown test should not be quarantined")
		}
	})
}
