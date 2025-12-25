package backup

import (
	"os"
	"time"

	"howett.net/plist"
)

// Info represents the parsed Info.plist from a backup
type Info struct {
	BuildVersion          string    `plist:"Build Version"`
	DeviceName            string    `plist:"Device Name"`
	DisplayName           string    `plist:"Display Name"`
	GUID                  string    `plist:"GUID"`
	ICCID                 string    `plist:"ICCID"`
	IMEI                  string    `plist:"IMEI"`
	MEID                  string    `plist:"MEID"`
	PhoneNumber           string    `plist:"Phone Number"`
	ProductName           string    `plist:"Product Name"`
	ProductType           string    `plist:"Product Type"`
	ProductVersion        string    `plist:"Product Version"`
	SerialNumber          string    `plist:"Serial Number"`
	TargetIdentifier      string    `plist:"Target Identifier"`
	UniqueIdentifier      string    `plist:"Unique Identifier"`
	LastBackupDate        time.Time `plist:"Last Backup Date"`
	ITunesVersion         string    `plist:"iTunes Version"`
	IsEncrypted           bool      `plist:"-"` // Derived from Manifest.plist
}

// ParseInfoPlist reads and parses the Info.plist file from a backup directory
func ParseInfoPlist(path string) (*Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var info Info
	decoder := plist.NewDecoder(f)
	if err := decoder.Decode(&info); err != nil {
		return nil, err
	}

	return &info, nil
}

// ManifestPlist represents the parsed Manifest.plist from a backup
type ManifestPlist struct {
	BackupKeyBag   []byte                 `plist:"BackupKeyBag"`
	Lockdown       map[string]interface{} `plist:"Lockdown"`
	Applications   map[string]interface{} `plist:"Applications"`
	IsEncrypted    bool                   `plist:"IsEncrypted"`
	WasPasscodeSet bool                   `plist:"WasPasscodeSet"`
	ManifestKey    []byte                 `plist:"ManifestKey"`
	Version        string                 `plist:"Version"`
	Date           time.Time              `plist:"Date"`
	SystemDomainsVersion string           `plist:"SystemDomainsVersion"`
}

// ParseManifestPlist reads and parses the Manifest.plist file from a backup directory
func ParseManifestPlist(path string) (*ManifestPlist, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var manifest ManifestPlist
	decoder := plist.NewDecoder(f)
	if err := decoder.Decode(&manifest); err != nil {
		return nil, err
	}

	return &manifest, nil
}

// StatusPlist represents the parsed Status.plist from a backup
type StatusPlist struct {
	BackupState string    `plist:"BackupState"`
	Date        time.Time `plist:"Date"`
	IsFullBackup bool     `plist:"IsFullBackup"`
	SnapshotState string  `plist:"SnapshotState"`
	UUID        string    `plist:"UUID"`
	Version     string    `plist:"Version"`
}

// ParseStatusPlist reads and parses the Status.plist file from a backup directory
func ParseStatusPlist(path string) (*StatusPlist, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var status StatusPlist
	decoder := plist.NewDecoder(f)
	if err := decoder.Decode(&status); err != nil {
		return nil, err
	}

	return &status, nil
}
