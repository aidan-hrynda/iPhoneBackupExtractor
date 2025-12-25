package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/extract"
	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/output"
)

func runInteractive() error {
	fmt.Println()
	fmt.Println("  📱 iPhone Backup Extractor")
	fmt.Println("  ─────────────────────────")
	fmt.Println()

	// Step 1: Find and list backups
	backups, err := backup.ListBackups()
	if err != nil {
		return fmt.Errorf("failed to list backups: %w", err)
	}

	if len(backups) == 0 {
		fmt.Println("  ⚠️  No backups found.")
		fmt.Println()
		fmt.Println("  Backups are stored at:")
		fmt.Println("  ~/Library/Application Support/MobileSync/Backup/")
		fmt.Println()
		fmt.Println("  Make sure you have Full Disk Access enabled for Terminal:")
		fmt.Println("  System Settings → Privacy & Security → Full Disk Access")
		fmt.Println()
		return nil
	}

	// Step 2: Let user pick a backup
	backupOptions := make([]string, len(backups))
	for i, b := range backups {
		encrypted := ""
		if b.IsEncrypted {
			encrypted = " 🔒"
		}
		backupOptions[i] = fmt.Sprintf("%s (%s) - iOS %s - %s%s",
			b.Info.DeviceName,
			b.ID[:8],
			b.Info.ProductVersion,
			b.Info.LastBackupDate.Format("2006-01-02"),
			encrypted,
		)
	}

	var selectedBackupIdx int
	backupPrompt := &survey.Select{
		Message: "Select a backup:",
		Options: backupOptions,
	}
	if err := survey.AskOne(backupPrompt, &selectedBackupIdx); err != nil {
		return err
	}

	selectedBackup := backups[selectedBackupIdx]
	fmt.Println()

	// Step 3: Handle encrypted backups
	if selectedBackup.IsEncrypted {
		fmt.Println("  🔒 This backup is encrypted.")
		fmt.Println()

		var password string
		passwordPrompt := &survey.Password{
			Message: "Enter backup password:",
		}
		if err := survey.AskOne(passwordPrompt, &password); err != nil {
			return err
		}

		fmt.Println()
		fmt.Print("  Unlocking backup... ")

		if err := selectedBackup.Unlock(password); err != nil {
			fmt.Println("❌")
			fmt.Println()
			fmt.Println("  ⚠️  Failed to unlock backup. Please check your password.")
			return nil
		}
		fmt.Println("✅")
	}

	// Load manifest
	fmt.Print("  Loading backup contents... ")
	if err := selectedBackup.LoadManifestDB(); err != nil {
		fmt.Println("❌")
		return fmt.Errorf("failed to load manifest: %w", err)
	}
	fmt.Println("✅")
	fmt.Println()

	// Step 4: Let user select what to extract
	extractorTypes := []string{
		"messages  - SMS and iMessage conversations",
		"contacts  - Address book",
		"photos    - Photos and videos",
		"calls     - Call history",
		"notes     - Notes app",
		"safari    - Safari history and bookmarks",
		"calendar  - Calendar events",
		"voicemail - Visual voicemail",
	}

	var selectedTypes []string
	typesPrompt := &survey.MultiSelect{
		Message: "What would you like to extract?",
		Options: extractorTypes,
		Default: extractorTypes, // All selected by default
	}
	if err := survey.AskOne(typesPrompt, &selectedTypes); err != nil {
		return err
	}

	if len(selectedTypes) == 0 {
		fmt.Println()
		fmt.Println("  No data types selected. Exiting.")
		return nil
	}

	// Parse selected types
	types := make([]string, len(selectedTypes))
	for i, t := range selectedTypes {
		types[i] = strings.Split(t, " ")[0]
	}
	fmt.Println()

	// Step 5: Media organization
	var organizeChoice string
	organizePrompt := &survey.Select{
		Message: "How should media files be organized?",
		Options: []string{
			"month - Folders by month (2024-01, 2024-02, ...)",
			"year  - Folders by year (2024, 2023, ...)",
			"flat  - All files in one folder",
		},
		Default: "month - Folders by month (2024-01, 2024-02, ...)",
	}
	if err := survey.AskOne(organizePrompt, &organizeChoice); err != nil {
		return err
	}
	organizeStyle := strings.Split(organizeChoice, " ")[0]
	fmt.Println()

	// Step 6: Output directory
	defaultOutput := filepath.Join(".", "iphone-backup-export")
	var outputDir string
	outputPrompt := &survey.Input{
		Message: "Output directory:",
		Default: defaultOutput,
	}
	if err := survey.AskOne(outputPrompt, &outputDir); err != nil {
		return err
	}
	fmt.Println()

	// Step 7: Confirm
	fmt.Println("  ─────────────────────────")
	fmt.Printf("  Backup:  %s\n", selectedBackup.Info.DeviceName)
	fmt.Printf("  Extract: %s\n", strings.Join(types, ", "))
	fmt.Printf("  Organize: %s\n", organizeStyle)
	fmt.Printf("  Output:  %s\n", outputDir)
	fmt.Println("  ─────────────────────────")
	fmt.Println()

	var confirm bool
	confirmPrompt := &survey.Confirm{
		Message: "Proceed with extraction?",
		Default: true,
	}
	if err := survey.AskOne(confirmPrompt, &confirm); err != nil {
		return err
	}

	if !confirm {
		fmt.Println()
		fmt.Println("  Cancelled.")
		return nil
	}

	fmt.Println()

	// Step 8: Run extraction
	writer, err := output.NewWriter("json", outputDir)
	if err != nil {
		return fmt.Errorf("failed to create output writer: %w", err)
	}

	extractors := extract.GetExtractors(types)
	successCount := 0

	for _, ext := range extractors {
		fmt.Printf("  Extracting %s... ", ext.Name())

		data, err := ext.Extract(selectedBackup)
		if err != nil {
			fmt.Printf("⚠️  %v\n", err)
			continue
		}

		if err := writer.Write(ext.Name(), data); err != nil {
			fmt.Printf("⚠️  %v\n", err)
			continue
		}

		// Export media if supported
		if mediaExt, ok := ext.(extract.MediaExtractor); ok {
			opts := extract.ExportOptions{Organize: organizeStyle}
			if err := mediaExt.ExportMedia(selectedBackup, outputDir, data, opts); err != nil {
				fmt.Printf("✅ (media export warning: %v)\n", err)
				successCount++
				continue
			}
		}

		fmt.Println("✅")
		successCount++
	}

	fmt.Println()
	fmt.Println("  ─────────────────────────")
	fmt.Printf("  ✅ Extraction complete!\n")
	fmt.Printf("  📁 Output: %s\n", outputDir)
	fmt.Printf("  📊 Extracted %d/%d data types\n", successCount, len(extractors))
	fmt.Println("  ─────────────────────────")
	fmt.Println()

	// Offer to open folder
	var openFolder bool
	openPrompt := &survey.Confirm{
		Message: "Open output folder?",
		Default: true,
	}
	if err := survey.AskOne(openPrompt, &openFolder); err != nil {
		return nil
	}

	if openFolder {
		// macOS open command
		exec.Command("open", outputDir).Start()
	}

	return nil
}
