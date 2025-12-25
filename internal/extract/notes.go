package extract

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

// NotesExtractor extracts Notes app data
type NotesExtractor struct{}

func (e *NotesExtractor) Name() string        { return "notes" }
func (e *NotesExtractor) Description() string { return "Notes app data" }

// Note represents a note
type Note struct {
	ID           int64     `json:"id"`
	Title        string    `json:"title"`
	Snippet      string    `json:"snippet"`
	Body         string    `json:"body,omitempty"`
	Folder       string    `json:"folder"`
	Account      string    `json:"account"`
	DateCreated  time.Time `json:"date_created"`
	DateModified time.Time `json:"date_modified"`
	IsPinned     bool      `json:"is_pinned"`
	IsLocked     bool      `json:"is_locked"`
	IsTrashed    bool      `json:"is_trashed"`
}

// NotesData is the complete notes export
type NotesData struct {
	ExportDate time.Time `json:"export_date"`
	TotalNotes int       `json:"total_notes"`
	Notes      []Note    `json:"notes"`
}

func (e *NotesExtractor) Extract(b *backup.Backup) (interface{}, error) {
	// Get the Notes database
	notesData, err := b.GetFileByPath("AppDomainGroup-group.com.apple.notes", "NoteStore.sqlite")
	if err != nil {
		return nil, fmt.Errorf("failed to get NoteStore.sqlite: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "notes-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(notesData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open NoteStore.sqlite: %w", err)
	}
	defer db.Close()

	return extractNotes(db)
}

func extractNotes(db *sql.DB) (*NotesData, error) {
	data := &NotesData{
		ExportDate: time.Now(),
		Notes:      make([]Note, 0),
	}

	// Try iOS 17+ schema first, fall back to older schema
	rows, err := db.Query(`
		SELECT
			ZICCLOUDSYNCINGOBJECT.Z_PK,
			COALESCE(ZICCLOUDSYNCINGOBJECT.ZTITLE1, ZICCLOUDSYNCINGOBJECT.ZTITLE, ''),
			COALESCE(ZICCLOUDSYNCINGOBJECT.ZSNIPPET, ''),
			COALESCE(ZICNOTEDATA.ZDATA, X''),
			COALESCE(folder.ZTITLE2, folder.ZTITLE, ''),
			COALESCE(account.ZNAME, ''),
			COALESCE(ZICCLOUDSYNCINGOBJECT.ZCREATIONDATE1, ZICCLOUDSYNCINGOBJECT.ZCREATIONDATE, 0),
			COALESCE(ZICCLOUDSYNCINGOBJECT.ZMODIFICATIONDATE1, ZICCLOUDSYNCINGOBJECT.ZMODIFICATIONDATE, 0),
			COALESCE(ZICCLOUDSYNCINGOBJECT.ZISPINNED, 0),
			COALESCE(ZICCLOUDSYNCINGOBJECT.ZISPASSWORDPROTECTED, 0),
			COALESCE(ZICCLOUDSYNCINGOBJECT.ZMARKEDFORDELETION, ZICCLOUDSYNCINGOBJECT.ZISMARKEDFORDELETION, 0)
		FROM ZICCLOUDSYNCINGOBJECT
		LEFT JOIN ZICNOTEDATA ON ZICCLOUDSYNCINGOBJECT.Z_PK = ZICNOTEDATA.ZNOTE
		LEFT JOIN ZICCLOUDSYNCINGOBJECT AS folder ON ZICCLOUDSYNCINGOBJECT.ZFOLDER = folder.Z_PK
		LEFT JOIN ZICCLOUDSYNCINGOBJECT AS account ON folder.ZACCOUNT4 = account.Z_PK OR folder.ZACCOUNT3 = account.Z_PK
		WHERE ZICCLOUDSYNCINGOBJECT.ZTITLE1 IS NOT NULL OR ZICCLOUDSYNCINGOBJECT.ZTITLE IS NOT NULL
		ORDER BY COALESCE(ZICCLOUDSYNCINGOBJECT.ZMODIFICATIONDATE1, ZICCLOUDSYNCINGOBJECT.ZMODIFICATIONDATE) DESC
	`)
	if err != nil {
		// Try simpler query for compatibility
		rows, err = db.Query(`
			SELECT
				Z_PK,
				COALESCE(ZTITLE1, ZTITLE, ''),
				COALESCE(ZSNIPPET, ''),
				COALESCE(ZCREATIONDATE1, ZCREATIONDATE, 0),
				COALESCE(ZMODIFICATIONDATE1, ZMODIFICATIONDATE, 0)
			FROM ZICCLOUDSYNCINGOBJECT
			WHERE ZTITLE1 IS NOT NULL OR ZTITLE IS NOT NULL
			ORDER BY COALESCE(ZMODIFICATIONDATE1, ZMODIFICATIONDATE) DESC
		`)
		if err != nil {
			return nil, fmt.Errorf("failed to query notes: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var n Note
			var dateCreated, dateModified float64

			err := rows.Scan(&n.ID, &n.Title, &n.Snippet, &dateCreated, &dateModified)
			if err != nil {
				continue
			}

			n.DateCreated = appleTimestampToTime(int64(dateCreated))
			n.DateModified = appleTimestampToTime(int64(dateModified))
			n.Body = n.Snippet

			data.Notes = append(data.Notes, n)
		}

		data.TotalNotes = len(data.Notes)
		return data, rows.Err()
	}
	defer rows.Close()

	for rows.Next() {
		var n Note
		var bodyData []byte
		var dateCreated, dateModified float64
		var pinned, locked, trashed int

		err := rows.Scan(
			&n.ID,
			&n.Title,
			&n.Snippet,
			&bodyData,
			&n.Folder,
			&n.Account,
			&dateCreated,
			&dateModified,
			&pinned,
			&locked,
			&trashed,
		)
		if err != nil {
			continue
		}

		n.DateCreated = appleTimestampToTime(int64(dateCreated))
		n.DateModified = appleTimestampToTime(int64(dateModified))
		n.IsPinned = pinned == 1
		n.IsLocked = locked == 1
		n.IsTrashed = trashed == 1

		// Note body is stored as gzipped protobuf, complex to parse
		// For now we just use the snippet
		n.Body = n.Snippet

		data.Notes = append(data.Notes, n)
	}

	data.TotalNotes = len(data.Notes)
	return data, rows.Err()
}
