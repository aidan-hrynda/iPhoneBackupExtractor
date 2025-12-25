package backup

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
	"howett.net/plist"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/crypto"
)

// ManifestFile represents a file entry in the Manifest.db
type ManifestFile struct {
	FileID       string
	Domain       string
	RelativePath string
	Flags        int
	Metadata     *FileMetadata
}

// FileMetadata represents the metadata stored in the file blob
type FileMetadata struct {
	Birth           int64  `plist:"Birth"`
	LastModified    int64  `plist:"LastModified"`
	LastStatusChange int64 `plist:"LastStatusChange"`
	Mode            int    `plist:"Mode"`
	InodeNumber     int64  `plist:"InodeNumber"`
	UserID          int    `plist:"UserID"`
	GroupID         int    `plist:"GroupID"`
	Size            int64  `plist:"Size"`
	ProtectionClass int    `plist:"ProtectionClass"`
	EncryptionKey   []byte `plist:"EncryptionKey"`
	RelativePath    string `plist:"RelativePath"`
}

// ManifestDB wraps the manifest database operations
type ManifestDB struct {
	db       *sql.DB
	files    map[string]*ManifestFile // indexed by domain-relativePath
	fileByID map[string]*ManifestFile // indexed by fileID
}

// Unlock decrypts the backup's keybag using the provided password
func (b *Backup) Unlock(password string) error {
	if !b.IsEncrypted {
		return nil // Nothing to unlock
	}

	if b.Manifest.BackupKeyBag == nil {
		return fmt.Errorf("no keybag found in manifest")
	}

	keybag, err := crypto.ParseKeybag(b.Manifest.BackupKeyBag)
	if err != nil {
		return fmt.Errorf("failed to parse keybag: %w", err)
	}

	if err := keybag.Unlock(password); err != nil {
		return fmt.Errorf("failed to unlock keybag: %w", err)
	}

	// Verify we have the required class keys (class 3 is commonly used)
	if _, err := keybag.GetClassKey(3); err != nil {
		return fmt.Errorf("incorrect password or keybag unlock failed")
	}

	b.keybag = keybag
	return nil
}

// LoadManifestDB loads and parses the Manifest.db file
func (b *Backup) LoadManifestDB() error {
	manifestDBPath := filepath.Join(b.Path, "Manifest.db")

	var dbData []byte
	var err error

	if b.IsEncrypted {
		if b.keybag == nil {
			return fmt.Errorf("backup is encrypted but not unlocked")
		}

		// Read the encrypted manifest
		encData, err := os.ReadFile(manifestDBPath)
		if err != nil {
			return fmt.Errorf("failed to read Manifest.db: %w", err)
		}

		// Decrypt it
		dbData, err = crypto.DecryptManifestDB(encData, b.Manifest.ManifestKey, b.keybag)
		if err != nil {
			return fmt.Errorf("failed to decrypt Manifest.db: %w", err)
		}

		// Write to temp file for SQLite to read
		tmpFile, err := os.CreateTemp("", "manifest-*.db")
		if err != nil {
			return fmt.Errorf("failed to create temp file: %w", err)
		}
		defer os.Remove(tmpFile.Name())

		if _, err := tmpFile.Write(dbData); err != nil {
			tmpFile.Close()
			return fmt.Errorf("failed to write temp file: %w", err)
		}
		tmpFile.Close()

		manifestDBPath = tmpFile.Name()
	}

	db, err := sql.Open("sqlite3", manifestDBPath+"?mode=ro")
	if err != nil {
		return fmt.Errorf("failed to open Manifest.db: %w", err)
	}

	mdb := &ManifestDB{
		db:       db,
		files:    make(map[string]*ManifestFile),
		fileByID: make(map[string]*ManifestFile),
	}

	if err := mdb.loadFiles(); err != nil {
		db.Close()
		return fmt.Errorf("failed to load files from manifest: %w", err)
	}

	b.manifestDB = mdb
	return nil
}

func (mdb *ManifestDB) loadFiles() error {
	rows, err := mdb.db.Query("SELECT fileID, domain, relativePath, flags, file FROM Files")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var fileID, domain, relativePath string
		var flags int
		var fileBlob []byte

		if err := rows.Scan(&fileID, &domain, &relativePath, &flags, &fileBlob); err != nil {
			return err
		}

		mf := &ManifestFile{
			FileID:       fileID,
			Domain:       domain,
			RelativePath: relativePath,
			Flags:        flags,
		}

		// Parse the file metadata blob (NSKeyedArchiver plist)
		if len(fileBlob) > 0 {
			metadata := parseFileBlobMetadata(fileBlob)
			if metadata != nil {
				mf.Metadata = metadata
			}
		}

		key := domain + "-" + relativePath
		mdb.files[key] = mf
		mdb.fileByID[fileID] = mf
	}

	return rows.Err()
}

// FindFile finds a file by domain and relative path
func (mdb *ManifestDB) FindFile(domain, relativePath string) *ManifestFile {
	return mdb.files[domain+"-"+relativePath]
}

// FindFileByID finds a file by its file ID
func (mdb *ManifestDB) FindFileByID(fileID string) *ManifestFile {
	return mdb.fileByID[fileID]
}

// ListFiles returns all files matching a domain and path prefix
func (mdb *ManifestDB) ListFiles(domain, pathPrefix string) []*ManifestFile {
	var matches []*ManifestFile
	for _, f := range mdb.files {
		if f.Domain == domain {
			if pathPrefix == "" || len(f.RelativePath) >= len(pathPrefix) && f.RelativePath[:len(pathPrefix)] == pathPrefix {
				matches = append(matches, f)
			}
		}
	}
	return matches
}

// ListByDomain returns all files for a given domain
func (mdb *ManifestDB) ListByDomain(domain string) []*ManifestFile {
	var matches []*ManifestFile
	for _, f := range mdb.files {
		if f.Domain == domain {
			matches = append(matches, f)
		}
	}
	return matches
}

// AllFiles returns all files in the manifest
func (mdb *ManifestDB) AllFiles() []*ManifestFile {
	files := make([]*ManifestFile, 0, len(mdb.files))
	for _, f := range mdb.files {
		files = append(files, f)
	}
	return files
}

// Close closes the database connection
func (mdb *ManifestDB) Close() error {
	return mdb.db.Close()
}

// NSKeyedArchiver plist structure
type nsKeyedArchive struct {
	Archiver string                   `plist:"$archiver"`
	Objects  []interface{}            `plist:"$objects"`
	Top      map[string]interface{}   `plist:"$top"`
	Version  int                      `plist:"$version"`
}

// parseFileBlobMetadata parses the NSKeyedArchiver format file blob
func parseFileBlobMetadata(data []byte) *FileMetadata {
	var archive nsKeyedArchive
	if _, err := plist.Unmarshal(data, &archive); err != nil {
		return nil
	}

	if len(archive.Objects) < 2 {
		return nil
	}

	// The file metadata is typically in $objects[1] as a dictionary
	// Find the root object
	var rootDict map[string]interface{}
	for _, obj := range archive.Objects {
		if dict, ok := obj.(map[string]interface{}); ok {
			// Look for the object with file metadata fields
			if _, hasSize := dict["Size"]; hasSize {
				rootDict = dict
				break
			}
			if _, hasEncKey := dict["EncryptionKey"]; hasEncKey {
				rootDict = dict
				break
			}
		}
	}

	if rootDict == nil {
		return nil
	}

	metadata := &FileMetadata{}

	// Extract fields - handle various numeric types
	if v, ok := rootDict["Size"].(int64); ok {
		metadata.Size = v
	} else if v, ok := rootDict["Size"].(uint64); ok {
		metadata.Size = int64(v)
	}

	if v, ok := rootDict["ProtectionClass"].(int64); ok {
		metadata.ProtectionClass = int(v)
	} else if v, ok := rootDict["ProtectionClass"].(uint64); ok {
		metadata.ProtectionClass = int(v)
	}

	// EncryptionKey is a UID reference to an NSData object in $objects
	if encKeyRef, ok := rootDict["EncryptionKey"]; ok {
		metadata.EncryptionKey = resolveData(encKeyRef, archive.Objects)
	}

	return metadata
}

// resolveData extracts []byte from an NSKeyedArchiver reference
// The data might be directly a []byte, a UID pointing to []byte,
// or a UID pointing to an NSData dict with "NS.data" key
func resolveData(ref interface{}, objects []interface{}) []byte {
	switch v := ref.(type) {
	case []byte:
		return v
	case plist.UID:
		idx := int(v)
		if idx < 0 || idx >= len(objects) {
			return nil
		}
		obj := objects[idx]

		// Direct []byte
		if data, ok := obj.([]byte); ok {
			return data
		}

		// NSData dict with "NS.data" key
		if dict, ok := obj.(map[string]interface{}); ok {
			if nsData, ok := dict["NS.data"]; ok {
				if data, ok := nsData.([]byte); ok {
					return data
				}
			}
		}
	}
	return nil
}

// GetFile retrieves and optionally decrypts a file's contents
func (b *Backup) GetFile(mf *ManifestFile) ([]byte, error) {
	filePath := filepath.Join(b.Path, crypto.FilePathFromID(mf.FileID))

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", mf.FileID, err)
	}

	// If encrypted, decrypt the file
	if b.IsEncrypted && mf.Metadata != nil && mf.Metadata.EncryptionKey != nil {
		fm := &crypto.FileMetadata{
			EncryptionKey:   mf.Metadata.EncryptionKey,
			ProtectionClass: uint32(mf.Metadata.ProtectionClass),
			FileSize:        mf.Metadata.Size,
		}
		return crypto.DecryptFile(data, fm, b.keybag)
	}

	return data, nil
}

// GetFileByPath retrieves a file by its domain and relative path
func (b *Backup) GetFileByPath(domain, relativePath string) ([]byte, error) {
	if b.manifestDB == nil {
		return nil, fmt.Errorf("manifest database not loaded")
	}

	mf := b.manifestDB.FindFile(domain, relativePath)
	if mf == nil {
		return nil, fmt.Errorf("file not found: %s/%s", domain, relativePath)
	}

	return b.GetFile(mf)
}

// GetManifestDB returns the manifest database
func (b *Backup) GetManifestDB() *ManifestDB {
	return b.manifestDB
}
