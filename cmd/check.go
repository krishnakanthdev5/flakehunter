package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/krishnakanthdev5/flakehunter/internal/parse"
	"github.com/krishnakanthdev5/flakehunter/internal/store"
)

var checkCmd = &cobra.Command{
	Use:   "check <file.xml>",
	Short: "Gate CI: exit 1 on real (non-quarantined) failures, exit 0 otherwise",
	Args:  cobra.ExactArgs(1),
	RunE:  runCheck,
}

func init() {
	rootCmd.AddCommand(checkCmd)
}

func runCheck(cmd *cobra.Command, args []string) error {
	results, err := parse.ParseFile(args[0])
	if err != nil {
		return fmt.Errorf("parse %s: %w", args[0], err)
	}

	s, err := store.New(dbPath, nil)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer s.Close()

	real, err := realFailingTests(s, results)
	if err != nil {
		return err
	}
	if len(real) > 0 {
		for _, name := range real {
			fmt.Fprintf(os.Stderr, "REAL FAILURE (not quarantined): %s\n", name)
		}
		os.Exit(1)
	}

	quarantined := 0
	for _, r := range results {
		if r.Status == "fail" || r.Status == "error" {
			quarantined++
		}
	}
	if quarantined > 0 {
		fmt.Fprintf(os.Stdout, "check passed: %d failure(s) are quarantined\n", quarantined)
	} else {
		fmt.Fprintln(os.Stdout, "check passed: no failures")
	}
	return nil
}

// realFailingTests returns names of tests that failed and are not quarantined.
// Extracted for testability — the cobra handler calls os.Exit on a non-empty result.
func realFailingTests(s *store.Store, results []parse.TestResult) ([]string, error) {
	var failures []string
	for _, r := range results {
		if r.Status != "fail" && r.Status != "error" {
			continue
		}
		q, err := s.IsQuarantined(r.Name)
		if err != nil {
			return nil, fmt.Errorf("check quarantine for %q: %w", r.Name, err)
		}
		if !q {
			failures = append(failures, r.Name)
		}
	}
	return failures, nil
}
