package extract

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

// VoicemailExtractor extracts voicemail data
type VoicemailExtractor struct{}

func (e *VoicemailExtractor) Name() string        { return "voicemail" }
func (e *VoicemailExtractor) Description() string { return "Visual voicemail messages" }

// Voicemail represents a voicemail message
type Voicemail struct {
	ID            int64     `json:"id"`
	Sender        string    `json:"sender"`
	CallbackNumber string   `json:"callback_number,omitempty"`
	Date          time.Time `json:"date"`
	Duration      int       `json:"duration"` // seconds
	Expiration    time.Time `json:"expiration,omitempty"`
	IsTrashed     bool      `json:"is_trashed"`
	IsRead        bool      `json:"is_read"`
	Transcription string    `json:"transcription,omitempty"`
	ExportPath    string    `json:"export_path,omitempty"` // Path to exported audio file
}

// VoicemailData is the complete voicemail export
type VoicemailData struct {
	ExportDate      time.Time   `json:"export_date"`
	TotalVoicemails int         `json:"total_voicemails"`
	Voicemails      []Voicemail `json:"voicemails"`
}

func (e *VoicemailExtractor) Extract(b *backup.Backup) (interface{}, error) {
	// Get the voicemail database
	vmData, err := b.GetFileByPath("HomeDomain", "Library/Voicemail/voicemail.db")
	if err != nil {
		return nil, fmt.Errorf("failed to get voicemail.db: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "voicemail-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(vmData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open voicemail.db: %w", err)
	}
	defer db.Close()

	return extractVoicemail(db)
}

func extractVoicemail(db *sql.DB) (*VoicemailData, error) {
	data := &VoicemailData{
		ExportDate: time.Now(),
		Voicemails: make([]Voicemail, 0),
	}

	// Try with transcription column, fall back without
	rows, err := db.Query(`
		SELECT
			ROWID,
			COALESCE(sender, ''),
			COALESCE(callback_num, ''),
			date,
			COALESCE(duration, 0),
			expiration,
			COALESCE(trashed_date, 0),
			COALESCE(flags, 0),
			COALESCE(transcription, '')
		FROM voicemail
		ORDER BY date DESC
	`)
	if err != nil {
		// iOS 17+ may not have transcription column
		rows, err = db.Query(`
			SELECT
				ROWID,
				COALESCE(sender, ''),
				COALESCE(callback_num, ''),
				date,
				COALESCE(duration, 0),
				expiration,
				COALESCE(trashed_date, 0),
				COALESCE(flags, 0)
			FROM voicemail
			ORDER BY date DESC
		`)
		if err != nil {
			return nil, fmt.Errorf("failed to query voicemail: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var vm Voicemail
			var dateFloat, expirationFloat, trashedFloat float64
			var flags int

			err := rows.Scan(
				&vm.ID,
				&vm.Sender,
				&vm.CallbackNumber,
				&dateFloat,
				&vm.Duration,
				&expirationFloat,
				&trashedFloat,
				&flags,
			)
			if err != nil {
				continue
			}

			vm.Date = appleTimestampToTime(int64(dateFloat))
			vm.Expiration = appleTimestampToTime(int64(expirationFloat))
			vm.IsTrashed = trashedFloat > 0
			vm.IsRead = flags&1 == 1

			data.Voicemails = append(data.Voicemails, vm)
		}

		data.TotalVoicemails = len(data.Voicemails)
		return data, rows.Err()
	}
	defer rows.Close()

	for rows.Next() {
		var vm Voicemail
		var dateFloat, expirationFloat, trashedFloat float64
		var flags int

		err := rows.Scan(
			&vm.ID,
			&vm.Sender,
			&vm.CallbackNumber,
			&dateFloat,
			&vm.Duration,
			&expirationFloat,
			&trashedFloat,
			&flags,
			&vm.Transcription,
		)
		if err != nil {
			continue
		}

		vm.Date = appleTimestampToTime(int64(dateFloat))
		vm.Expiration = appleTimestampToTime(int64(expirationFloat))
		vm.IsTrashed = trashedFloat > 0
		vm.IsRead = flags&1 == 1

		data.Voicemails = append(data.Voicemails, vm)
	}

	data.TotalVoicemails = len(data.Voicemails)
	return data, rows.Err()
}

// ExportMedia implements MediaExtractor interface - exports voicemail audio files
func (e *VoicemailExtractor) ExportMedia(b *backup.Backup, outputDir string, data interface{}, opts ExportOptions) error {
	mdb := b.GetManifestDB()
	if mdb == nil {
		return fmt.Errorf("manifest database not loaded")
	}

	voicemailDir := filepath.Join(outputDir, "voicemail_audio")
	if err := os.MkdirAll(voicemailDir, 0755); err != nil {
		return fmt.Errorf("failed to create voicemail directory: %w", err)
	}

	exported := 0

	// Export all files from HomeDomain/Library/Voicemail/
	vmFiles := mdb.ListFiles("HomeDomain", "Library/Voicemail/")
	for _, mf := range vmFiles {
		filename := filepath.Base(mf.RelativePath)
		ext := strings.ToLower(filepath.Ext(filename))
		// Voicemail files are typically .amr or .m4a
		if ext != ".amr" && ext != ".m4a" && ext != ".wav" && ext != ".mp3" {
			continue
		}

		fileData, err := b.GetFile(mf)
		if err != nil {
			continue
		}

		exportPath := filepath.Join(voicemailDir, filename)
		if err := os.WriteFile(exportPath, fileData, 0644); err != nil {
			continue
		}
		exported++
	}

	fmt.Printf("  Exported %d voicemail audio files to %s\n", exported, voicemailDir)
	return nil
}
