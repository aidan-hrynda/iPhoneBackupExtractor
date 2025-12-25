package backup

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/crypto"
)

const (
	// DefaultBackupPath is the default location for iPhone backups on macOS
	DefaultBackupPath = "~/Library/Application Support/MobileSync/Backup"
)

// Backup represents an iPhone backup
type Backup struct {
	Path        string
	ID          string // The folder name (device hash)
	Info        *Info
	Manifest    *ManifestPlist
	Status      *StatusPlist
	IsEncrypted bool
	keybag      *crypto.Keybag
	manifestDB  *ManifestDB
}

// ExpandPath expands ~ to the user's home directory
func ExpandPath(path string) (string, error) {
	if len(path) > 0 && path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	}
	return path, nil
}

// GetBackupPath returns the expanded default backup path
func GetBackupPath() (string, error) {
	return ExpandPath(DefaultBackupPath)
}

// ListBackups returns all available iPhone backups
func ListBackups() ([]*Backup, error) {
	backupPath, err := GetBackupPath()
	if err != nil {
		return nil, fmt.Errorf("failed to get backup path: %w", err)
	}

	entries, err := os.ReadDir(backupPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("backup directory does not exist: %s", backupPath)
		}
		return nil, fmt.Errorf("failed to read backup directory: %w", err)
	}

	var backups []*Backup
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		backupDir := filepath.Join(backupPath, entry.Name())
		backup, err := LoadBackup(backupDir)
		if err != nil {
			// Skip directories that aren't valid backups
			continue
		}
		backups = append(backups, backup)
	}

	return backups, nil
}

// LoadBackup loads a backup from the given path
func LoadBackup(path string) (*Backup, error) {
	// Check if the directory exists
	stat, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("backup path does not exist: %w", err)
	}
	if !stat.IsDir() {
		return nil, fmt.Errorf("backup path is not a directory")
	}

	backup := &Backup{
		Path: path,
		ID:   filepath.Base(path),
	}

	// Parse Info.plist
	infoPlistPath := filepath.Join(path, "Info.plist")
	info, err := ParseInfoPlist(infoPlistPath)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Info.plist: %w", err)
	}
	backup.Info = info

	// Parse Manifest.plist
	manifestPlistPath := filepath.Join(path, "Manifest.plist")
	manifest, err := ParseManifestPlist(manifestPlistPath)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Manifest.plist: %w", err)
	}
	backup.Manifest = manifest
	backup.IsEncrypted = manifest.IsEncrypted

	// Parse Status.plist (optional)
	statusPlistPath := filepath.Join(path, "Status.plist")
	status, err := ParseStatusPlist(statusPlistPath)
	if err == nil {
		backup.Status = status
	}

	return backup, nil
}

// FindBackup finds a backup by ID (folder name or partial match)
func FindBackup(id string) (*Backup, error) {
	backupPath, err := GetBackupPath()
	if err != nil {
		return nil, err
	}

	// Try exact match first
	exactPath := filepath.Join(backupPath, id)
	if backup, err := LoadBackup(exactPath); err == nil {
		return backup, nil
	}

	// Try partial match
	entries, err := os.ReadDir(backupPath)
	if err != nil {
		return nil, err
	}

	var matches []*Backup
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		// Check if ID is a prefix of the folder name
		if len(entry.Name()) >= len(id) && entry.Name()[:len(id)] == id {
			backupDir := filepath.Join(backupPath, entry.Name())
			if backup, err := LoadBackup(backupDir); err == nil {
				matches = append(matches, backup)
			}
		}
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("no backup found matching '%s'", id)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("multiple backups match '%s', please be more specific", id)
	}

	return matches[0], nil
}

// Summary returns a formatted summary of the backup
func (b *Backup) Summary() string {
	encrypted := "No"
	if b.IsEncrypted {
		encrypted = "Yes"
	}

	return fmt.Sprintf(`Backup ID:    %s
Device Name:  %s
Product:      %s (%s)
iOS Version:  %s
Last Backup:  %s
Encrypted:    %s`,
		b.ID,
		b.Info.DeviceName,
		b.Info.ProductName,
		b.Info.ProductType,
		b.Info.ProductVersion,
		b.Info.LastBackupDate.Format("2006-01-02 15:04:05"),
		encrypted,
	)
}
