package extract

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

// SafariExtractor extracts Safari history and bookmarks
type SafariExtractor struct{}

func (e *SafariExtractor) Name() string        { return "safari" }
func (e *SafariExtractor) Description() string { return "Safari history and bookmarks" }

// HistoryEntry represents a Safari history entry
type HistoryEntry struct {
	ID          int64     `json:"id"`
	URL         string    `json:"url"`
	Title       string    `json:"title"`
	VisitCount  int       `json:"visit_count"`
	LastVisited time.Time `json:"last_visited"`
}

// Bookmark represents a Safari bookmark
type Bookmark struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Folder   string `json:"folder"`
	Position int    `json:"position"`
}

// SafariData is the complete Safari export
type SafariData struct {
	ExportDate     time.Time      `json:"export_date"`
	TotalHistory   int            `json:"total_history"`
	TotalBookmarks int            `json:"total_bookmarks"`
	History        []HistoryEntry `json:"history"`
	Bookmarks      []Bookmark     `json:"bookmarks"`
}

func (e *SafariExtractor) Extract(b *backup.Backup) (interface{}, error) {
	data := &SafariData{
		ExportDate: time.Now(),
		History:    make([]HistoryEntry, 0),
		Bookmarks:  make([]Bookmark, 0),
	}

	// Extract history
	if history, err := extractSafariHistory(b); err == nil {
		data.History = history
		data.TotalHistory = len(history)
	}

	// Extract bookmarks
	if bookmarks, err := extractSafariBookmarks(b); err == nil {
		data.Bookmarks = bookmarks
		data.TotalBookmarks = len(bookmarks)
	}

	return data, nil
}

func extractSafariHistory(b *backup.Backup) ([]HistoryEntry, error) {
	// Get the Safari history database
	historyData, err := b.GetFileByPath("HomeDomain", "Library/Safari/History.db")
	if err != nil {
		return nil, fmt.Errorf("failed to get History.db: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "safari-history-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(historyData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open History.db: %w", err)
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT
			history_items.id,
			history_items.url,
			COALESCE(history_visits.title, ''),
			history_items.visit_count,
			history_visits.visit_time
		FROM history_items
		LEFT JOIN history_visits ON history_items.id = history_visits.history_item
		ORDER BY history_visits.visit_time DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query history: %w", err)
	}
	defer rows.Close()

	var history []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		var visitTime float64

		err := rows.Scan(&h.ID, &h.URL, &h.Title, &h.VisitCount, &visitTime)
		if err != nil {
			continue
		}

		h.LastVisited = appleTimestampToTime(int64(visitTime))
		history = append(history, h)
	}

	return history, rows.Err()
}

func extractSafariBookmarks(b *backup.Backup) ([]Bookmark, error) {
	// Get the Safari bookmarks database
	bookmarksData, err := b.GetFileByPath("HomeDomain", "Library/Safari/Bookmarks.db")
	if err != nil {
		return nil, fmt.Errorf("failed to get Bookmarks.db: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "safari-bookmarks-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(bookmarksData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open Bookmarks.db: %w", err)
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT
			b.id,
			COALESCE(b.title, ''),
			COALESCE(b.url, ''),
			COALESCE(p.title, ''),
			b.order_index
		FROM bookmarks b
		LEFT JOIN bookmarks p ON b.parent = p.id
		WHERE b.url IS NOT NULL AND b.url != ''
		ORDER BY b.parent, b.order_index
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query bookmarks: %w", err)
	}
	defer rows.Close()

	var bookmarks []Bookmark
	for rows.Next() {
		var bm Bookmark
		err := rows.Scan(&bm.ID, &bm.Title, &bm.URL, &bm.Folder, &bm.Position)
		if err != nil {
			continue
		}
		bookmarks = append(bookmarks, bm)
	}

	return bookmarks, rows.Err()
}
