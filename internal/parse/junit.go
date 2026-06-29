package parse

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

// TestResult is a single test case outcome parsed from JUnit XML.
type TestResult struct {
	Name       string
	Status     string // pass, fail, error, skip
	DurationMs int64
	Message    string
}

// xmlTestSuites is the root element when wrapped in <testsuites>.
type xmlTestSuites struct {
	XMLName    xml.Name       `xml:"testsuites"`
	TestSuites []xmlTestSuite `xml:"testsuite"`
}

type xmlTestSuite struct {
	XMLName   xml.Name      `xml:"testsuite"`
	Name      string        `xml:"name,attr"`
	TestCases []xmlTestCase `xml:"testcase"`
}

type xmlTestCase struct {
	Name      string      `xml:"name,attr"`
	ClassName string      `xml:"classname,attr"`
	Time      float64     `xml:"time,attr"`
	Failure   *xmlMessage `xml:"failure"`
	Error     *xmlMessage `xml:"error"`
	Skipped   *xmlMessage `xml:"skipped"`
}

type xmlMessage struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// ParseFile reads a JUnit XML file and returns all test results.
func ParseFile(path string) ([]TestResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads JUnit XML from r and returns all test results.
// Handles both <testsuites> root and bare <testsuite> root.
func Parse(r io.Reader) ([]TestResult, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read xml: %w", err)
	}

	var results []TestResult

	// Try <testsuites> wrapper first.
	var suites xmlTestSuites
	if err := xml.Unmarshal(data, &suites); err == nil && suites.XMLName.Local == "testsuites" {
		for _, s := range suites.TestSuites {
			results = append(results, convertSuite(s)...)
		}
		return results, nil
	}

	// Fall back to bare <testsuite>.
	var suite xmlTestSuite
	if err := xml.Unmarshal(data, &suite); err != nil {
		return nil, fmt.Errorf("parse xml: %w", err)
	}
	results = append(results, convertSuite(suite)...)
	return results, nil
}

func convertSuite(s xmlTestSuite) []TestResult {
	results := make([]TestResult, 0, len(s.TestCases))
	for _, tc := range s.TestCases {
		results = append(results, convertCase(tc))
	}
	return results
}

func convertCase(tc xmlTestCase) TestResult {
	name := testName(tc)
	status, message := statusOf(tc)
	return TestResult{
		Name:       name,
		Status:     status,
		DurationMs: secondsToMs(tc.Time),
		Message:    message,
	}
}

// testName returns "ClassName.Name" when both are non-empty, otherwise just Name.
func testName(tc xmlTestCase) string {
	cn := strings.TrimSpace(tc.ClassName)
	n := strings.TrimSpace(tc.Name)
	if cn != "" && n != "" {
		return cn + "." + n
	}
	if n != "" {
		return n
	}
	return cn
}

func statusOf(tc xmlTestCase) (status, message string) {
	if tc.Error != nil {
		msg := tc.Error.Message
		if msg == "" {
			msg = strings.TrimSpace(tc.Error.Body)
		}
		return "error", msg
	}
	if tc.Failure != nil {
		msg := tc.Failure.Message
		if msg == "" {
			msg = strings.TrimSpace(tc.Failure.Body)
		}
		return "fail", msg
	}
	if tc.Skipped != nil {
		msg := tc.Skipped.Message
		if msg == "" {
			msg = strings.TrimSpace(tc.Skipped.Body)
		}
		return "skip", msg
	}
	return "pass", ""
}

func secondsToMs(secs float64) int64 {
	return int64(math.Round(secs * 1000))
}
