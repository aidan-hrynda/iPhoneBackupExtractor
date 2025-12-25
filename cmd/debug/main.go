package main

import (
	"encoding/hex"
	"fmt"
	"os"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: debug <backup-id> [password]")
		os.Exit(1)
	}

	b, err := backup.FindBackup(os.Args[1])
	if err != nil {
		fmt.Printf("Error finding backup: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Backup: %s\n", b.Info.DeviceName)
	fmt.Printf("Encrypted: %v\n", b.IsEncrypted)

	if len(os.Args) >= 3 {
		password := os.Args[2]

		if err := b.Unlock(password); err != nil {
			fmt.Printf("Unlock failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Backup unlocked!")

		if err := b.LoadManifestDB(); err != nil {
			fmt.Printf("Load manifest failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Manifest loaded!")

		// Find sms.db in manifest - query directly
		mdb := b.GetManifestDB()
		mf := mdb.FindFile("HomeDomain", "Library/SMS/sms.db")
		if mf == nil {
			fmt.Println("sms.db not found in manifest")
		} else {
			fmt.Printf("Found sms.db: FileID=%s\n", mf.FileID)
			if mf.Metadata != nil {
				fmt.Printf("  ProtectionClass: %d\n", mf.Metadata.ProtectionClass)
				fmt.Printf("  Size: %d\n", mf.Metadata.Size)
				fmt.Printf("  EncryptionKey: %s (len=%d)\n", hex.EncodeToString(mf.Metadata.EncryptionKey), len(mf.Metadata.EncryptionKey))
			} else {
				fmt.Println("  Metadata is nil!")
			}
		}

		// Let me query the db directly to see the raw blob
		fmt.Println("\n=== Raw query ===")
		files := mdb.ListFiles("HomeDomain", "Library/SMS/sms.db")
		for _, f := range files {
			fmt.Printf("File: %s\n", f.RelativePath)
			fmt.Printf("  FileID: %s\n", f.FileID)
		}

		// Try to get sms.db
		fmt.Println("\nTrying to read sms.db...")
		data, err := b.GetFileByPath("HomeDomain", "Library/SMS/sms.db")
		if err != nil {
			fmt.Printf("Error: %v\n", err)
		} else {
			fmt.Printf("Got %d bytes\n", len(data))
			// Show first 100 bytes
			if len(data) > 100 {
				fmt.Printf("First 100 bytes: %s\n", hex.EncodeToString(data[:100]))
			} else {
				fmt.Printf("Data: %s\n", hex.EncodeToString(data))
			}
			// Check SQLite header
			if len(data) >= 16 {
				header := string(data[:16])
				if header[:6] == "SQLite" {
					fmt.Println("Valid SQLite header!")
				} else {
					fmt.Printf("Invalid header: %q\n", header)
				}
			}
		}
	}
}
