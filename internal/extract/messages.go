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

// MessagesExtractor extracts SMS and iMessage data
type MessagesExtractor struct{}

func (e *MessagesExtractor) Name() string        { return "messages" }
func (e *MessagesExtractor) Description() string { return "SMS and iMessage conversations" }

// Message represents a single message
type Message struct {
	ID            int64     `json:"id"`
	GUID          string    `json:"guid"`
	Text          string    `json:"text"`
	Handle        string    `json:"handle"` // Phone number or email
	IsFromMe      bool      `json:"is_from_me"`
	Date          time.Time `json:"date"`
	DateRead      time.Time `json:"date_read,omitempty"`
	DateDelivered time.Time `json:"date_delivered,omitempty"`
	Service       string    `json:"service"` // iMessage or SMS
	ChatID        string    `json:"chat_id"`
	Attachments   []string  `json:"attachments,omitempty"`
}

// Conversation represents a message thread
type Conversation struct {
	ChatID       string    `json:"chat_id"`
	DisplayName  string    `json:"display_name"`
	Participants []string  `json:"participants"`
	Messages     []Message `json:"messages"`
}

// MessagesData is the complete messages export
type MessagesData struct {
	ExportDate    time.Time       `json:"export_date"`
	TotalMessages int             `json:"total_messages"`
	Conversations []*Conversation `json:"conversations"`
}

func (e *MessagesExtractor) Extract(b *backup.Backup) (interface{}, error) {
	// Get the SMS database
	smsData, err := b.GetFileByPath("HomeDomain", "Library/SMS/sms.db")
	if err != nil {
		return nil, fmt.Errorf("failed to get sms.db: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "sms-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(smsData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open sms.db: %w", err)
	}
	defer db.Close()

	// Extract conversations and messages
	return extractMessages(db)
}

func extractMessages(db *sql.DB) (*MessagesData, error) {
	data := &MessagesData{
		ExportDate:    time.Now(),
		Conversations: make([]*Conversation, 0),
	}

	// Get all chats
	chats, err := getChats(db)
	if err != nil {
		return nil, fmt.Errorf("failed to get chats: %w", err)
	}

	for _, chat := range chats {
		// Get messages for this chat
		messages, err := getMessagesForChat(db, chat.ChatID)
		if err != nil {
			continue // Skip chats with errors
		}
		chat.Messages = messages
		data.TotalMessages += len(messages)
		data.Conversations = append(data.Conversations, chat)
	}

	return data, nil
}

func getChats(db *sql.DB) ([]*Conversation, error) {
	rows, err := db.Query(`
		SELECT
			c.ROWID,
			c.chat_identifier,
			c.display_name,
			c.service_name
		FROM chat c
		ORDER BY c.ROWID
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chats []*Conversation
	for rows.Next() {
		var rowID int64
		var chatID, displayName, serviceName string
		if err := rows.Scan(&rowID, &chatID, &displayName, &serviceName); err != nil {
			continue
		}

		chat := &Conversation{
			ChatID:      chatID,
			DisplayName: displayName,
			Messages:    make([]Message, 0),
		}

		// Get participants for this chat
		participants, _ := getChatParticipants(db, rowID)
		chat.Participants = participants

		chats = append(chats, chat)
	}

	return chats, rows.Err()
}

func getChatParticipants(db *sql.DB, chatRowID int64) ([]string, error) {
	rows, err := db.Query(`
		SELECT h.id
		FROM handle h
		JOIN chat_handle_join chj ON h.ROWID = chj.handle_id
		WHERE chj.chat_id = ?
	`, chatRowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var participants []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			continue
		}
		participants = append(participants, id)
	}
	return participants, rows.Err()
}

func getMessagesForChat(db *sql.DB, chatIdentifier string) ([]Message, error) {
	rows, err := db.Query(`
		SELECT
			m.ROWID,
			m.guid,
			m.text,
			COALESCE(h.id, ''),
			m.is_from_me,
			m.date,
			m.date_read,
			m.date_delivered,
			m.service
		FROM message m
		LEFT JOIN handle h ON m.handle_id = h.ROWID
		JOIN chat_message_join cmj ON m.ROWID = cmj.message_id
		JOIN chat c ON cmj.chat_id = c.ROWID
		WHERE c.chat_identifier = ?
		ORDER BY m.date ASC
	`, chatIdentifier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var msg Message
		var dateInt, dateReadInt, dateDeliveredInt int64

		err := rows.Scan(
			&msg.ID,
			&msg.GUID,
			&msg.Text,
			&msg.Handle,
			&msg.IsFromMe,
			&dateInt,
			&dateReadInt,
			&dateDeliveredInt,
			&msg.Service,
		)
		if err != nil {
			continue
		}

		// Convert Apple timestamps (nanoseconds since 2001-01-01) to time.Time
		msg.Date = appleTimestampToTime(dateInt)
		msg.DateRead = appleTimestampToTime(dateReadInt)
		msg.DateDelivered = appleTimestampToTime(dateDeliveredInt)
		msg.ChatID = chatIdentifier

		messages = append(messages, msg)
	}

	return messages, rows.Err()
}

// appleTimestampToTime converts Apple's Core Data timestamp to time.Time
// Apple uses nanoseconds since 2001-01-01 00:00:00 UTC
func appleTimestampToTime(ts int64) time.Time {
	if ts == 0 {
		return time.Time{}
	}

	// Apple epoch is 2001-01-01 00:00:00 UTC
	appleEpoch := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

	// The timestamp could be in seconds or nanoseconds
	// If > 1e12, it's likely nanoseconds
	if ts > 1e12 {
		return appleEpoch.Add(time.Duration(ts) * time.Nanosecond)
	}
	return appleEpoch.Add(time.Duration(ts) * time.Second)
}

// ExportMedia implements MediaExtractor interface - exports message attachments
func (e *MessagesExtractor) ExportMedia(b *backup.Backup, outputDir string, data interface{}, opts ExportOptions) error {
	mdb := b.GetManifestDB()
	if mdb == nil {
		return fmt.Errorf("manifest database not loaded")
	}

	attachmentsDir := filepath.Join(outputDir, "attachments")
	if err := os.MkdirAll(attachmentsDir, 0755); err != nil {
		return fmt.Errorf("failed to create attachments directory: %w", err)
	}

	exported := 0

	// Export all files from MediaDomain/Library/SMS/Attachments/
	attachmentFiles := mdb.ListFiles("MediaDomain", "Library/SMS/Attachments/")
	for _, mf := range attachmentFiles {
		// Skip non-media files
		filename := filepath.Base(mf.RelativePath)
		ext := strings.ToLower(filepath.Ext(filename))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".gif" &&
			ext != ".heic" && ext != ".mov" && ext != ".mp4" && ext != ".m4v" &&
			ext != ".caf" && ext != ".amr" && ext != ".mp3" && ext != ".m4a" &&
			ext != ".aac" && ext != ".3gp" && ext != ".vcf" && ext != ".pdf" {
			continue
		}

		fileData, err := b.GetFile(mf)
		if err != nil {
			continue
		}

		// Create subdirectory structure to avoid filename collisions
		relDir := filepath.Dir(mf.RelativePath)
		relDir = strings.TrimPrefix(relDir, "Library/SMS/Attachments/")
		exportDir := filepath.Join(attachmentsDir, relDir)
		if err := os.MkdirAll(exportDir, 0755); err != nil {
			continue
		}

		exportPath := filepath.Join(exportDir, filename)
		if err := os.WriteFile(exportPath, fileData, 0644); err != nil {
			continue
		}
		exported++
	}

	fmt.Printf("  Exported %d message attachments to %s\n", exported, attachmentsDir)
	return nil
}
