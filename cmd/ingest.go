package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/krishnakanthdev5/flakehunter/internal/parse"
	"github.com/krishnakanthdev5/flakehunter/internal/store"
)

var (
	ingestCommit  string
	ingestBranch  string
	ingestURL     string
	ingestAttempt int
)

var ingestCmd = &cobra.Command{
	Use:   "ingest <file.xml>",
	Short: "Parse JUnit XML and store test results",
	Args:  cobra.ExactArgs(1),
	RunE:  runIngest,
}

func init() {
	ingestCmd.Flags().StringVar(&ingestCommit, "commit", "", "git commit SHA (required)")
	ingestCmd.Flags().StringVar(&ingestBranch, "branch", "", "branch name")
	ingestCmd.Flags().StringVar(&ingestURL, "url", "", "CI build URL")
	ingestCmd.Flags().IntVar(&ingestAttempt, "attempt", 1, "retry attempt number")
	_ = ingestCmd.MarkFlagRequired("commit")

	rootCmd.AddCommand(ingestCmd)
}

func runIngest(cmd *cobra.Command, args []string) error {
	xmlPath := args[0]

	results, err := parse.ParseFile(xmlPath)
	if err != nil {
		return fmt.Errorf("parse %s: %w", xmlPath, err)
	}

	s, err := store.New(dbPath, nil)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer s.Close()

	runID, err := s.InsertRun(ingestCommit, ingestBranch, ingestURL, ingestAttempt)
	if err != nil {
		return fmt.Errorf("insert run: %w", err)
	}

	passed, failed, skipped, errored := 0, 0, 0, 0
	for _, r := range results {
		testID, err := s.UpsertTest(r.Name)
		if err != nil {
			return fmt.Errorf("upsert test %q: %w", r.Name, err)
		}
		if err := s.InsertResult(runID, testID, r.Status, r.DurationMs, r.Message); err != nil {
			return fmt.Errorf("insert result for %q: %w", r.Name, err)
		}
		switch r.Status {
		case "pass":
			passed++
		case "fail":
			failed++
		case "error":
			errored++
		case "skip":
			skipped++
		}
	}

	fmt.Fprintf(os.Stdout, "ingested %d tests (pass=%d fail=%d error=%d skip=%d) for commit %s\n",
		len(results), passed, failed, errored, skipped, ingestCommit)
	return nil
}
