package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"

	"github.com/krishnakanthdev5/flakehunter/internal/score"
	"github.com/krishnakanthdev5/flakehunter/internal/store"
)

var (
	reportDays   int
	reportFormat string
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Show ranked flaky tests",
	RunE:  runReport,
}

func init() {
	reportCmd.Flags().IntVar(&reportDays, "days", 30, "look-back window in days")
	reportCmd.Flags().StringVar(&reportFormat, "format", "table", "output format: table or json")
	rootCmd.AddCommand(reportCmd)
}

func runReport(cmd *cobra.Command, args []string) error {
	if reportFormat != "table" && reportFormat != "json" {
		return fmt.Errorf("unknown format %q: must be table or json", reportFormat)
	}

	s, err := store.New(dbPath, nil)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer s.Close()

	results, err := score.Run(s.DB(), reportDays, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("score: %w", err)
	}

	if reportFormat == "json" {
		return printJSON(results)
	}
	return printTable(results)
}

func printJSON(results []score.ScoredTest) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}

func printTable(results []score.ScoredTest) error {
	if len(results) == 0 {
		fmt.Println("No flaky tests found.")
		return nil
	}

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"SCORE", "FLAKY/CHECKED", "TEST NAME", "STATUS"})
	table.SetBorder(false)
	table.SetColumnSeparator("  ")
	table.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	table.SetAlignment(tablewriter.ALIGN_LEFT)
	table.SetHeaderLine(true)
	table.SetAutoWrapText(false)

	for _, st := range results {
		name := st.Name
		status := ""
		switch {
		case st.Quarantined:
			name = "[Q] " + name
			status = "quarantined"
		case st.AutoQuarantine:
			status = "! auto-quarantine"
		}

		table.Append([]string{
			fmt.Sprintf("%.3f", st.FlakeScore),
			fmt.Sprintf("%d/%d", st.FlakyCommits, st.CheckableCommits),
			name,
			status,
		})
	}

	table.Render()
	return nil
}
