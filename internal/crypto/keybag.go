package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"golang.org/x/crypto/pbkdf2"
)

// Protection classes for iOS data protection
const (
	ProtectionClassA  = 1  // Complete protection
	ProtectionClassB  = 2  // Protected unless open
	ProtectionClassC  = 3  // Protected until first auth
	ProtectionClassD  = 4  // No protection
	ProtectionClassE  = 5  // Protected until first auth, no backup
	ProtectionClassF  = 6  // Same as C, no backup
	ProtectionClassG  = 7  // Same as D, no backup
	ProtectionClassH  = 8  // Same as A, no backup
	ProtectionClassI  = 9  // Same as B, no backup
	ProtectionClassJ  = 10 // Same as C, this device only
	ProtectionClassK  = 11 // Same as D, this device only
)

// Keybag tag types
const (
	TagVERS = "VERS" // Version
	TagTYPE = "TYPE" // Keybag type
	TagUUID = "UUID" // Keybag UUID
	TagHMCK = "HMCK" // HMAC key
	TagWRAP = "WRAP" // Wrap flags
	TagSALT = "SALT" // PBKDF2 salt
	TagITER = "ITER" // PBKDF2 iterations
	TagDPSL = "DPSL" // Double protection salt
	TagDPIC = "DPIC" // Double protection iteration count
	TagDPWT = "DPWT" // Double protection wrap type
	TagUUID2 = "UUID" // Class UUID
	TagCLAS = "CLAS" // Protection class
	TagWPKY = "WPKY" // Wrapped key
	TagKTYP = "KTYP" // Key type
)

// Keybag represents a parsed iOS keybag
type Keybag struct {
	Version    uint32
	Type       uint32
	UUID       []byte
	Salt       []byte
	Iterations uint32
	DPSalt     []byte // Double protection salt
	DPIter     uint32 // Double protection iterations
	ClassKeys  map[uint32]*ClassKey
	Unlocked   bool
}

// ClassKey represents a wrapped class key
type ClassKey struct {
	Class      uint32
	WrappedKey []byte
	Key        []byte // Unwrapped key (after unlock)
	WrapFlags  uint32
	KeyType    uint32
}

// ParseKeybag parses a binary keybag from Manifest.plist
func ParseKeybag(data []byte) (*Keybag, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("keybag data too short")
	}

	kb := &Keybag{
		ClassKeys: make(map[uint32]*ClassKey),
	}

	var currentClass *ClassKey

	offset := 0
	for offset < len(data) {
		if offset+8 > len(data) {
			break
		}

		tag := string(data[offset : offset+4])
		length := binary.BigEndian.Uint32(data[offset+4 : offset+8])
		offset += 8

		if offset+int(length) > len(data) {
			break
		}

		value := data[offset : offset+int(length)]
		offset += int(length)

		switch tag {
		case TagVERS:
			if len(value) >= 4 {
				kb.Version = binary.BigEndian.Uint32(value)
			}
		case TagTYPE:
			if len(value) >= 4 {
				kb.Type = binary.BigEndian.Uint32(value)
			}
		case TagUUID:
			if currentClass == nil {
				kb.UUID = value
			}
		case TagSALT:
			kb.Salt = value
		case TagITER:
			if len(value) >= 4 {
				kb.Iterations = binary.BigEndian.Uint32(value)
			}
		case TagDPSL:
			kb.DPSalt = value
		case TagDPIC:
			if len(value) >= 4 {
				kb.DPIter = binary.BigEndian.Uint32(value)
			}
		case TagCLAS:
			if len(value) >= 4 {
				classNum := binary.BigEndian.Uint32(value)
				currentClass = &ClassKey{Class: classNum}
				kb.ClassKeys[classNum] = currentClass
			}
		case TagWRAP:
			if currentClass != nil && len(value) >= 4 {
				currentClass.WrapFlags = binary.BigEndian.Uint32(value)
			}
		case TagWPKY:
			if currentClass != nil {
				currentClass.WrappedKey = value
			}
		case TagKTYP:
			if currentClass != nil && len(value) >= 4 {
				currentClass.KeyType = binary.BigEndian.Uint32(value)
			}
		}
	}

	return kb, nil
}

// Unlock decrypts the keybag class keys using the backup password
func (kb *Keybag) Unlock(password string) error {
	// Derive the key using PBKDF2
	// iOS uses double PBKDF2 for backup passwords
	passKey := DeriveKeyFromPassword(password, kb.Salt, kb.Iterations, kb.DPSalt, kb.DPIter)

	// Unwrap each class key
	for _, ck := range kb.ClassKeys {
		if ck.WrappedKey == nil || len(ck.WrappedKey) == 0 {
			continue
		}

		// Class keys are wrapped with AES key wrap (RFC 3394)
		unwrapped, err := AESKeyUnwrap(passKey, ck.WrappedKey)
		if err != nil {
			// Some keys may not be unwrappable with this password
			continue
		}
		ck.Key = unwrapped
	}

	kb.Unlocked = true
	return nil
}

// GetClassKey returns the unwrapped key for a protection class
func (kb *Keybag) GetClassKey(class uint32) ([]byte, error) {
	if !kb.Unlocked {
		return nil, fmt.Errorf("keybag is not unlocked")
	}

	ck, ok := kb.ClassKeys[class]
	if !ok {
		return nil, fmt.Errorf("no key for class %d", class)
	}

	if ck.Key == nil {
		return nil, fmt.Errorf("class %d key not available", class)
	}

	return ck.Key, nil
}

// DeriveKeyFromPassword derives a key from a password using PBKDF2
// For iOS 10.2+ with double protection (DPWT=1):
//   1. PBKDF2(password, DPSL, DPIC, SHA256) -> 32 bytes
//   2. PBKDF2(result, SALT, ITER, SHA1) -> 32 bytes
func DeriveKeyFromPassword(password string, salt []byte, iterations uint32, dpSalt []byte, dpIterations uint32) []byte {
	var key []byte

	// If double protection is enabled (iOS 10.2+)
	if dpSalt != nil && len(dpSalt) > 0 && dpIterations > 0 {
		// First pass: password with DP salt and DP iterations using SHA256
		key = pbkdf2.Key([]byte(password), dpSalt, int(dpIterations), 32, sha256.New)
		// Second pass: result with regular salt and iterations using SHA1
		key = pbkdf2.Key(key, salt, int(iterations), 32, sha1.New)
	} else {
		// Legacy: single PBKDF2 pass
		key = pbkdf2.Key([]byte(password), salt, int(iterations), 32, sha256.New)
	}

	return key
}

// AESKeyUnwrap implements RFC 3394 AES Key Unwrap
func AESKeyUnwrap(kek, wrapped []byte) ([]byte, error) {
	if len(wrapped) < 24 || len(wrapped)%8 != 0 {
		return nil, fmt.Errorf("invalid wrapped key length")
	}

	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}

	n := len(wrapped)/8 - 1
	a := make([]byte, 8)
	copy(a, wrapped[:8])
	r := make([][]byte, n)
	for i := 0; i < n; i++ {
		r[i] = make([]byte, 8)
		copy(r[i], wrapped[8*(i+1):8*(i+2)])
	}

	for j := 5; j >= 0; j-- {
		for i := n; i >= 1; i-- {
			// A ^= (n*j)+i
			t := uint64(n*j + i)
			for k := 7; k >= 0 && t > 0; k-- {
				a[k] ^= byte(t & 0xff)
				t >>= 8
			}

			// B = AES-1(K, A | R[i])
			b := make([]byte, 16)
			copy(b[:8], a)
			copy(b[8:], r[i-1])
			block.Decrypt(b, b)

			copy(a, b[:8])
			copy(r[i-1], b[8:])
		}
	}

	// Check integrity
	defaultIV := []byte{0xA6, 0xA6, 0xA6, 0xA6, 0xA6, 0xA6, 0xA6, 0xA6}
	if !bytes.Equal(a, defaultIV) {
		return nil, fmt.Errorf("key unwrap failed: integrity check failed")
	}

	// Concatenate R values
	result := make([]byte, n*8)
	for i := 0; i < n; i++ {
		copy(result[i*8:], r[i])
	}

	return result, nil
}

// DecryptManifestDB decrypts the Manifest.db file
func DecryptManifestDB(data []byte, manifestKey []byte, keybag *Keybag) ([]byte, error) {
	if len(manifestKey) < 4 {
		return nil, fmt.Errorf("manifest key too short")
	}

	// The manifestKey starts with 4 bytes for the class, then the wrapped key
	class := binary.LittleEndian.Uint32(manifestKey[:4])
	wrappedKey := manifestKey[4:]

	// Get the class key
	classKey, err := keybag.GetClassKey(class)
	if err != nil {
		return nil, fmt.Errorf("failed to get class key: %w", err)
	}

	// Unwrap the manifest key
	manifestDecryptKey, err := AESKeyUnwrap(classKey, wrappedKey)
	if err != nil {
		return nil, fmt.Errorf("failed to unwrap manifest key: %w", err)
	}

	// Decrypt the manifest database using AES-CBC with zero IV
	return DecryptAESCBC(data, manifestDecryptKey, nil)
}

// DecryptAESCBC decrypts data using AES-CBC
func DecryptAESCBC(data, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	if iv == nil {
		iv = make([]byte, aes.BlockSize)
	}

	if len(data)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("ciphertext is not a multiple of block size")
	}

	mode := cipher.NewCBCDecrypter(block, iv)
	decrypted := make([]byte, len(data))
	mode.CryptBlocks(decrypted, data)

	// Remove PKCS7 padding
	return UnpadPKCS7(decrypted)
}

// UnpadPKCS7 removes PKCS7 padding
func UnpadPKCS7(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty data")
	}

	padLen := int(data[len(data)-1])
	if padLen > len(data) || padLen > aes.BlockSize {
		return nil, fmt.Errorf("invalid padding")
	}

	for i := 0; i < padLen; i++ {
		if data[len(data)-1-i] != byte(padLen) {
			return nil, fmt.Errorf("invalid padding")
		}
	}

	return data[:len(data)-padLen], nil
}
