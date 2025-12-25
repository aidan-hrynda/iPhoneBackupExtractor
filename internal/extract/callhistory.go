package extract

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

// CallHistoryExtractor extracts call log data
type CallHistoryExtractor struct{}

func (e *CallHistoryExtractor) Name() string        { return "calls" }
func (e *CallHistoryExtractor) Description() string { return "Call history log" }

// CallRecord represents a call record
type CallRecord struct {
	ID           int64     `json:"id"`
	Address      string    `json:"address"` // Phone number
	Date         time.Time `json:"date"`
	Duration     int       `json:"duration"` // seconds
	CallType     string    `json:"call_type"` // incoming, outgoing, missed
	Service      string    `json:"service"`   // Phone, FaceTime Audio, FaceTime Video
	CountryCode  string    `json:"country_code,omitempty"`
	Answered     bool      `json:"answered"`
	IsFromMe     bool      `json:"is_from_me"`
	ContactName  string    `json:"contact_name,omitempty"`
}

// CallHistoryData is the complete call history export
type CallHistoryData struct {
	ExportDate    time.Time    `json:"export_date"`
	TotalCalls    int          `json:"total_calls"`
	IncomingCalls int          `json:"incoming_calls"`
	OutgoingCalls int          `json:"outgoing_calls"`
	MissedCalls   int          `json:"missed_calls"`
	Calls         []CallRecord `json:"calls"`
}

func (e *CallHistoryExtractor) Extract(b *backup.Backup) (interface{}, error) {
	// Get the CallHistory database
	callData, err := b.GetFileByPath("HomeDomain", "Library/CallHistoryDB/CallHistory.storedata")
	if err != nil {
		return nil, fmt.Errorf("failed to get CallHistory.storedata: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "callhistory-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(callData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open CallHistory.storedata: %w", err)
	}
	defer db.Close()

	return extractCallHistory(db)
}

func extractCallHistory(db *sql.DB) (*CallHistoryData, error) {
	data := &CallHistoryData{
		ExportDate: time.Now(),
		Calls:      make([]CallRecord, 0),
	}

	rows, err := db.Query(`
		SELECT
			Z_PK,
			COALESCE(ZADDRESS, ''),
			ZDATE,
			COALESCE(ZDURATION, 0),
			ZORIGINATED,
			ZANSWERED,
			COALESCE(ZSERVICE_PROVIDER, ''),
			COALESCE(ZISO_COUNTRY_CODE, ''),
			COALESCE(ZNAME, '')
		FROM ZCALLRECORD
		ORDER BY ZDATE DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query call history: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c CallRecord
		var dateFloat float64
		var originated, answered int

		err := rows.Scan(
			&c.ID,
			&c.Address,
			&dateFloat,
			&c.Duration,
			&originated,
			&answered,
			&c.Service,
			&c.CountryCode,
			&c.ContactName,
		)
		if err != nil {
			continue
		}

		c.Date = appleTimestampToTime(int64(dateFloat))
		c.IsFromMe = originated == 1
		c.Answered = answered == 1

		// Determine call type
		if originated == 1 {
			c.CallType = "outgoing"
			data.OutgoingCalls++
		} else if answered == 1 {
			c.CallType = "incoming"
			data.IncomingCalls++
		} else {
			c.CallType = "missed"
			data.MissedCalls++
		}

		data.Calls = append(data.Calls, c)
	}

	data.TotalCalls = len(data.Calls)
	return data, rows.Err()
}
