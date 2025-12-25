package extract

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

// CalendarExtractor extracts calendar events
type CalendarExtractor struct{}

func (e *CalendarExtractor) Name() string        { return "calendar" }
func (e *CalendarExtractor) Description() string { return "Calendar events" }

// CalendarEvent represents a calendar event
type CalendarEvent struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Location    string    `json:"location,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
	IsAllDay    bool      `json:"is_all_day"`
	Calendar    string    `json:"calendar"`
	Recurrence  string    `json:"recurrence,omitempty"`
	URL         string    `json:"url,omitempty"`
}

// Calendar represents a calendar
type Calendar struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Color  string `json:"color,omitempty"`
	Type   string `json:"type"` // local, subscribed, caldav, etc.
}

// CalendarData is the complete calendar export
type CalendarData struct {
	ExportDate  time.Time       `json:"export_date"`
	TotalEvents int             `json:"total_events"`
	Calendars   []Calendar      `json:"calendars"`
	Events      []CalendarEvent `json:"events"`
}

func (e *CalendarExtractor) Extract(b *backup.Backup) (interface{}, error) {
	// Get the Calendar database
	calData, err := b.GetFileByPath("HomeDomain", "Library/Calendar/Calendar.sqlitedb")
	if err != nil {
		return nil, fmt.Errorf("failed to get Calendar.sqlitedb: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "calendar-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(calData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open Calendar.sqlitedb: %w", err)
	}
	defer db.Close()

	return extractCalendar(db)
}

func extractCalendar(db *sql.DB) (*CalendarData, error) {
	data := &CalendarData{
		ExportDate: time.Now(),
		Calendars:  make([]Calendar, 0),
		Events:     make([]CalendarEvent, 0),
	}

	// Extract calendars
	calRows, err := db.Query(`
		SELECT
			ROWID,
			COALESCE(title, ''),
			COALESCE(color, ''),
			COALESCE(type, '')
		FROM Calendar
	`)
	if err == nil {
		defer calRows.Close()
		for calRows.Next() {
			var c Calendar
			if err := calRows.Scan(&c.ID, &c.Title, &c.Color, &c.Type); err == nil {
				data.Calendars = append(data.Calendars, c)
			}
		}
	}

	// Extract events - try with location, fall back without
	eventRows, err := db.Query(`
		SELECT
			CalendarItem.ROWID,
			COALESCE(CalendarItem.summary, ''),
			COALESCE(CalendarItem.location, ''),
			COALESCE(CalendarItem.description, ''),
			CalendarItem.start_date,
			CalendarItem.end_date,
			COALESCE(CalendarItem.all_day, 0),
			COALESCE(Calendar.title, ''),
			COALESCE(CalendarItem.url, '')
		FROM CalendarItem
		LEFT JOIN Calendar ON CalendarItem.calendar_id = Calendar.ROWID
		ORDER BY CalendarItem.start_date DESC
	`)
	if err != nil {
		// iOS 17+ may have different schema - try without location
		eventRows, err = db.Query(`
			SELECT
				CalendarItem.ROWID,
				COALESCE(CalendarItem.summary, ''),
				COALESCE(CalendarItem.description, ''),
				CalendarItem.start_date,
				CalendarItem.end_date,
				COALESCE(CalendarItem.all_day, 0),
				COALESCE(Calendar.title, '')
			FROM CalendarItem
			LEFT JOIN Calendar ON CalendarItem.calendar_id = Calendar.ROWID
			ORDER BY CalendarItem.start_date DESC
		`)
		if err != nil {
			return nil, fmt.Errorf("failed to query events: %w", err)
		}
		defer eventRows.Close()

		for eventRows.Next() {
			var e CalendarEvent
			var startDate, endDate float64
			var allDay int

			err := eventRows.Scan(
				&e.ID,
				&e.Title,
				&e.Notes,
				&startDate,
				&endDate,
				&allDay,
				&e.Calendar,
			)
			if err != nil {
				continue
			}

			e.StartDate = appleTimestampToTime(int64(startDate))
			e.EndDate = appleTimestampToTime(int64(endDate))
			e.IsAllDay = allDay == 1

			data.Events = append(data.Events, e)
		}

		data.TotalEvents = len(data.Events)
		return data, eventRows.Err()
	}
	defer eventRows.Close()

	for eventRows.Next() {
		var e CalendarEvent
		var startDate, endDate float64
		var allDay int

		err := eventRows.Scan(
			&e.ID,
			&e.Title,
			&e.Location,
			&e.Notes,
			&startDate,
			&endDate,
			&allDay,
			&e.Calendar,
			&e.URL,
		)
		if err != nil {
			continue
		}

		e.StartDate = appleTimestampToTime(int64(startDate))
		e.EndDate = appleTimestampToTime(int64(endDate))
		e.IsAllDay = allDay == 1

		data.Events = append(data.Events, e)
	}

	data.TotalEvents = len(data.Events)
	return data, eventRows.Err()
}
