package crypto

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
)

// FileMetadata represents encryption metadata for a backup file
type FileMetadata struct {
	EncryptionKey   []byte
	ProtectionClass uint32
	FileSize        int64
}

// DecryptFile decrypts a file from the backup using its metadata
func DecryptFile(data []byte, metadata *FileMetadata, keybag *Keybag) ([]byte, error) {
	if metadata.EncryptionKey == nil || len(metadata.EncryptionKey) < 4 {
		return nil, fmt.Errorf("no encryption key in metadata")
	}

	// The encryption key starts with the protection class
	class := binary.LittleEndian.Uint32(metadata.EncryptionKey[:4])
	wrappedKey := metadata.EncryptionKey[4:]

	// Get the class key from the keybag
	classKey, err := keybag.GetClassKey(class)
	if err != nil {
		return nil, fmt.Errorf("failed to get class key for class %d: %w", class, err)
	}

	// Unwrap the file key
	fileKey, err := AESKeyUnwrap(classKey, wrappedKey)
	if err != nil {
		return nil, fmt.Errorf("failed to unwrap file key: %w", err)
	}

	// Decrypt the file using AES-CBC with zero IV
	decrypted, err := DecryptAESCBC(data, fileKey, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt file: %w", err)
	}

	// Truncate to actual file size if specified
	if metadata.FileSize > 0 && int64(len(decrypted)) > metadata.FileSize {
		decrypted = decrypted[:metadata.FileSize]
	}

	return decrypted, nil
}

// FileIDFromPath computes the file ID (hash) for a domain/path combination
// This is used to locate files in the backup directory structure
func FileIDFromPath(domain, relativePath string) string {
	h := sha1.New()
	h.Write([]byte(domain + "-" + relativePath))
	hash := h.Sum(nil)
	return fmt.Sprintf("%x", hash)
}

// FilePathFromID returns the path within the backup directory for a file ID
// Files are stored in subdirectories based on first 2 chars of hash
func FilePathFromID(fileID string) string {
	if len(fileID) < 2 {
		return fileID
	}
	return fileID[:2] + "/" + fileID
}
