package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/extract"
	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/output"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func runList(cmd *cobra.Command, args []string) error {
	backups, err := backup.ListBackups()
	if err != nil {
		return err
	}

	if len(backups) == 0 {
		fmt.Println("No backups found.")
		return nil
	}

	fmt.Printf("Found %d backup(s):\n\n", len(backups))
	for i, b := range backups {
		encrypted := ""
		if b.IsEncrypted {
			encrypted = " [encrypted]"
		}
		fmt.Printf("%d. %s\n", i+1, b.ID[:8]+"...")
		fmt.Printf("   Device: %s (%s)\n", b.Info.DeviceName, b.Info.ProductName)
		fmt.Printf("   iOS:    %s%s\n", b.Info.ProductVersion, encrypted)
		fmt.Printf("   Date:   %s\n", b.Info.LastBackupDate.Format("2006-01-02 15:04:05"))
		fmt.Println()
	}

	return nil
}

func runInfo(cmd *cobra.Command, args []string) error {
	b, err := backup.FindBackup(args[0])
	if err != nil {
		return err
	}

	fmt.Println(b.Summary())
	fmt.Println()

	// Show additional details
	if b.Info.PhoneNumber != "" {
		fmt.Printf("Phone:        %s\n", b.Info.PhoneNumber)
	}
	if b.Info.SerialNumber != "" {
		fmt.Printf("Serial:       %s\n", b.Info.SerialNumber)
	}
	if b.Info.IMEI != "" {
		fmt.Printf("IMEI:         %s\n", b.Info.IMEI)
	}

	return nil
}

func runExtract(cmd *cobra.Command, args []string) error {
	b, err := backup.FindBackup(args[0])
	if err != nil {
		return err
	}

	fmt.Printf("Extracting from: %s (%s)\n", b.Info.DeviceName, b.ID[:8]+"...")

	// Handle encrypted backups
	if b.IsEncrypted {
		// Read password from file if specified
		if passwordFile != "" {
			pwBytes, err := os.ReadFile(passwordFile)
			if err != nil {
				return fmt.Errorf("failed to read password file: %w", err)
			}
			// Trim trailing newline if present
			password = strings.TrimSuffix(string(pwBytes), "\n")
			password = strings.TrimSuffix(password, "\r")
		}

		if password == "" {
			fmt.Print("Backup is encrypted. Enter password: ")
			pwBytes, err := term.ReadPassword(int(syscall.Stdin))
			if err != nil {
				return fmt.Errorf("failed to read password: %w", err)
			}
			fmt.Println()
			password = string(pwBytes)
		}

		if err := b.Unlock(password); err != nil {
			return fmt.Errorf("failed to decrypt backup: %w", err)
		}
		fmt.Println("Backup unlocked successfully.")
	}

	// Parse manifest database
	if err := b.LoadManifestDB(); err != nil {
		return fmt.Errorf("failed to load manifest database: %w", err)
	}

	// Determine which types to extract
	extractTypes := parseTypes(types)

	// Create output writer
	writer, err := output.NewWriter(format, outputDir)
	if err != nil {
		return fmt.Errorf("failed to create output writer: %w", err)
	}

	// Run extractors
	extractors := extract.GetExtractors(extractTypes)
	for _, ext := range extractors {
		if dryRun {
			fmt.Printf("[dry-run] Would extract: %s\n", ext.Name())
			continue
		}

		fmt.Printf("Extracting %s...\n", ext.Name())
		data, err := ext.Extract(b)
		if err != nil {
			fmt.Printf("  Warning: %v\n", err)
			continue
		}

		if err := writer.Write(ext.Name(), data); err != nil {
			fmt.Printf("  Warning: failed to write %s: %v\n", ext.Name(), err)
		}

		// If extractor supports media export, export files too
		if mediaExt, ok := ext.(extract.MediaExtractor); ok {
			opts := extract.ExportOptions{Organize: organize}
			if err := mediaExt.ExportMedia(b, outputDir, data, opts); err != nil {
				fmt.Printf("  Warning: failed to export media: %v\n", err)
			}
		}
	}

	if !dryRun {
		fmt.Printf("\nExtraction complete. Output written to: %s\n", outputDir)
	}

	return nil
}

func parseTypes(types string) []string {
	if types == "all" {
		return nil // nil means all types
	}
	return strings.Split(types, ",")
}
