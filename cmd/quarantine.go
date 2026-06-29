package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/krishnakanthdev5/flakehunter/internal/store"
)

var quarantineListFormat string

var quarantineCmd = &cobra.Command{
	Use:   "quarantine",
	Short: "Manage the test quarantine list",
}

var quarantineAddCmd = &cobra.Command{
	Use:   "add <test-name>",
	Short: "Add a test to the quarantine list",
	Args:  cobra.ExactArgs(1),
	RunE:  runQuarantineAdd,
}

var quarantineRemoveCmd = &cobra.Command{
	Use:   "remove <test-name>",
	Short: "Remove a test from the quarantine list",
	Args:  cobra.ExactArgs(1),
	RunE:  runQuarantineRemove,
}

var quarantineListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all quarantined tests",
	RunE:  runQuarantineList,
}

func init() {
	quarantineListCmd.Flags().StringVar(&quarantineListFormat, "format", "names", "output format: names or json")
	quarantineCmd.AddCommand(quarantineAddCmd, quarantineRemoveCmd, quarantineListCmd)
	rootCmd.AddCommand(quarantineCmd)
}

func runQuarantineAdd(cmd *cobra.Command, args []string) error {
	s, err := store.New(dbPath, nil)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer s.Close()
	if err := s.QuarantineAdd(args[0]); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "quarantined: %s\n", args[0])
	return nil
}

func runQuarantineRemove(cmd *cobra.Command, args []string) error {
	s, err := store.New(dbPath, nil)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer s.Close()
	if err := s.QuarantineRemove(args[0]); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "unquarantined: %s\n", args[0])
	return nil
}

func runQuarantineList(cmd *cobra.Command, args []string) error {
	if quarantineListFormat != "names" && quarantineListFormat != "json" {
		return fmt.Errorf("unknown format %q: must be names or json", quarantineListFormat)
	}
	s, err := store.New(dbPath, nil)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer s.Close()
	list, err := s.QuarantineList()
	if err != nil {
		return err
	}
	if quarantineListFormat == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(list)
	}
	for _, qt := range list {
		fmt.Fprintln(os.Stdout, qt.Name)
	}
	return nil
}
