package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "ibe",
	Short: "iPhone Backup Extractor",
	Long: `A CLI tool for extracting data from iPhone backups, including encrypted backups.

Run without arguments for interactive mode, or use subcommands for direct access.`,
	Run: func(cmd *cobra.Command, args []string) {
		// Run interactive mode when no subcommand is given
		if err := runInteractive(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(infoCmd)
	rootCmd.AddCommand(extractCmd)
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List available iPhone backups",
	RunE:  runList,
}

var infoCmd = &cobra.Command{
	Use:   "info [backup-id]",
	Short: "Show detailed information about a backup",
	Args:  cobra.ExactArgs(1),
	RunE:  runInfo,
}

var extractCmd = &cobra.Command{
	Use:   "extract [backup-id]",
	Short: "Extract data from a backup",
	Args:  cobra.ExactArgs(1),
	RunE:  runExtract,
}

var (
	outputDir    string
	format       string
	types        string
	password     string
	passwordFile string
	dryRun       bool
	organize     string
)

func init() {
	extractCmd.Flags().StringVarP(&outputDir, "output", "o", "", "Output directory (required)")
	extractCmd.Flags().StringVarP(&format, "format", "f", "json", "Output format: json, csv, raw, all")
	extractCmd.Flags().StringVarP(&types, "types", "t", "all", "Data types to extract (comma-separated)")
	extractCmd.Flags().StringVarP(&password, "password", "p", "", "Backup password (will prompt if encrypted)")
	extractCmd.Flags().StringVar(&passwordFile, "password-file", "", "Read password from file (avoids shell escaping issues)")
	extractCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show what would be extracted without writing")
	extractCmd.Flags().StringVar(&organize, "organize", "month", "Media organization: month (2024-01), year (2024), or flat")
	extractCmd.MarkFlagRequired("output")
}
