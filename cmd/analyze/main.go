package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: analyze <backup-id> <password>")
		os.Exit(1)
	}

	b, err := backup.FindBackup(os.Args[1])
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	if err := b.Unlock(os.Args[2]); err != nil {
		fmt.Printf("Unlock error: %v\n", err)
		os.Exit(1)
	}

	if err := b.LoadManifestDB(); err != nil {
		fmt.Printf("Manifest error: %v\n", err)
		os.Exit(1)
	}

	mdb := b.GetManifestDB()
	files := mdb.AllFiles()

	// Show CameraRollDomain paths
	fmt.Println("=== CameraRollDomain sample paths ===")
	count := 0
	for _, f := range files {
		if f.Domain == "CameraRollDomain" && count < 30 {
			fmt.Printf("  %s\n", f.RelativePath)
			count++
		}
	}

	// Count by subdirectory
	fmt.Println("\n=== CameraRollDomain subdirs ===")
	subdirs := make(map[string]int)
	for _, f := range files {
		if f.Domain == "CameraRollDomain" {
			parts := strings.SplitN(f.RelativePath, "/", 3)
			if len(parts) >= 2 {
				subdirs[parts[0]+"/"+parts[1]]++
			} else {
				subdirs[f.RelativePath]++
			}
		}
	}
	var ss []string
	for s := range subdirs {
		ss = append(ss, s)
	}
	sort.Slice(ss, func(i, j int) bool { return subdirs[ss[i]] > subdirs[ss[j]] })
	for _, s := range ss {
		fmt.Printf("%6d  %s\n", subdirs[s], s)
	}

	// Show MediaDomain
	fmt.Println("\n=== MediaDomain sample paths ===")
	count = 0
	for _, f := range files {
		if f.Domain == "MediaDomain" && count < 20 {
			fmt.Printf("  %s\n", f.RelativePath)
			count++
		}
	}
}
