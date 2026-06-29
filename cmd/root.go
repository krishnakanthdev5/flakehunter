package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var dbPath string

var rootCmd = &cobra.Command{
	Use:   "flakehunter",
	Short: "Detect and quarantine flaky tests in any CI pipeline",
	Long: `FlakeHunter finds tests that both pass and fail on the same git commit SHA —
the definition of a flaky test. One binary. No config. Language-agnostic.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&dbPath, "db", ".flakehunter/data.db", "path to SQLite database")
}
