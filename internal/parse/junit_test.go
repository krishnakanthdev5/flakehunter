package parse

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		xml     string
		want    []TestResult
		wantErr bool
	}{
		{
			name: "passing testsuites wrapper",
			xml: `<?xml version="1.0"?>
<testsuites>
  <testsuite name="pkg">
    <testcase name="TestOK" classname="pkg" time="0.1"/>
  </testsuite>
</testsuites>`,
			want: []TestResult{
				{Name: "pkg.TestOK", Status: "pass", DurationMs: 100},
			},
		},
		{
			name: "bare testsuite root",
			xml: `<?xml version="1.0"?>
<testsuite name="pkg">
  <testcase name="TestOK" classname="pkg" time="0.25"/>
</testsuite>`,
			want: []TestResult{
				{Name: "pkg.TestOK", Status: "pass", DurationMs: 250},
			},
		},
		{
			name: "failure with message",
			xml: `<testsuite name="pkg">
  <testcase name="TestFail" classname="pkg" time="0.05">
    <failure message="got 1 want 0">body text</failure>
  </testcase>
</testsuite>`,
			want: []TestResult{
				{Name: "pkg.TestFail", Status: "fail", DurationMs: 50, Message: "got 1 want 0"},
			},
		},
		{
			name: "failure without message attr falls back to body",
			xml: `<testsuite name="pkg">
  <testcase name="TestFail" classname="pkg" time="0">
    <failure>body only</failure>
  </testcase>
</testsuite>`,
			want: []TestResult{
				{Name: "pkg.TestFail", Status: "fail", DurationMs: 0, Message: "body only"},
			},
		},
		{
			name: "error element",
			xml: `<testsuite name="pkg">
  <testcase name="TestErr" classname="pkg" time="0.01">
    <error message="panic: nil deref"/>
  </testcase>
</testsuite>`,
			want: []TestResult{
				{Name: "pkg.TestErr", Status: "error", DurationMs: 10, Message: "panic: nil deref"},
			},
		},
		{
			name: "skipped element",
			xml: `<testsuite name="pkg">
  <testcase name="TestSkip" classname="pkg" time="0">
    <skipped message="not implemented"/>
  </testcase>
</testsuite>`,
			want: []TestResult{
				{Name: "pkg.TestSkip", Status: "skip", DurationMs: 0, Message: "not implemented"},
			},
		},
		{
			name: "no classname falls back to name only",
			xml: `<testsuite name="pkg">
  <testcase name="TestAlone" time="0.2"/>
</testsuite>`,
			want: []TestResult{
				{Name: "TestAlone", Status: "pass", DurationMs: 200},
			},
		},
		{
			name: "empty testsuites returns empty slice",
			xml:  `<testsuites></testsuites>`,
			want: nil,
		},
		{
			name:    "invalid xml returns error",
			xml:     `not xml at all`,
			wantErr: true,
		},
		{
			name: "multiple suites",
			xml: `<testsuites>
  <testsuite name="pkg1">
    <testcase name="TestA" classname="pkg1" time="0.1"/>
  </testsuite>
  <testsuite name="pkg2">
    <testcase name="TestB" classname="pkg2" time="0.2"/>
  </testsuite>
</testsuites>`,
			want: []TestResult{
				{Name: "pkg1.TestA", Status: "pass", DurationMs: 100},
				{Name: "pkg2.TestB", Status: "pass", DurationMs: 200},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tt.xml))
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len(results) = %d, want %d\ngot:  %v\nwant: %v", len(got), len(tt.want), got, tt.want)
			}
			for i, r := range got {
				w := tt.want[i]
				if r.Name != w.Name {
					t.Errorf("[%d] Name = %q, want %q", i, r.Name, w.Name)
				}
				if r.Status != w.Status {
					t.Errorf("[%d] Status = %q, want %q", i, r.Status, w.Status)
				}
				if r.DurationMs != w.DurationMs {
					t.Errorf("[%d] DurationMs = %d, want %d", i, r.DurationMs, w.DurationMs)
				}
				if r.Message != w.Message {
					t.Errorf("[%d] Message = %q, want %q", i, r.Message, w.Message)
				}
			}
		})
	}
}

func TestParseFile_Fixtures(t *testing.T) {
	tests := []struct {
		file      string
		wantCount int
		wantNames []string
	}{
		{
			file:      "../../testdata/passing.xml",
			wantCount: 2,
			wantNames: []string{"com.example.FooTest.TestAdd", "com.example.FooTest.TestSubtract"},
		},
		{
			file:      "../../testdata/mixed.xml",
			wantCount: 2,
			wantNames: []string{"com.example.FlakyTest.TestRace", "com.example.FlakyTest.TestRace"},
		},
		{
			file:      "../../testdata/empty.xml",
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got, err := ParseFile(tt.file)
			if err != nil {
				t.Fatalf("ParseFile(%q): %v", tt.file, err)
			}
			if len(got) != tt.wantCount {
				t.Fatalf("got %d results, want %d", len(got), tt.wantCount)
			}
			for i, name := range tt.wantNames {
				if got[i].Name != name {
					t.Errorf("[%d] Name = %q, want %q", i, got[i].Name, name)
				}
			}
		})
	}
}
