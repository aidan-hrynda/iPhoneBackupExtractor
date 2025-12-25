package extract

import (
	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

// Extractor defines the interface for data extractors
type Extractor interface {
	// Name returns the name of this extractor
	Name() string

	// Description returns a description of what this extractor does
	Description() string

	// Extract extracts data from the backup
	Extract(b *backup.Backup) (interface{}, error)
}

// ExportOptions configures how media files are exported
type ExportOptions struct {
	// Organize controls directory structure: "month" (2024-01), "year" (2024), or "flat"
	Organize string
}

// MediaExtractor is an optional interface for extractors that can export media files
type MediaExtractor interface {
	Extractor
	// ExportMedia exports media files to the output directory
	ExportMedia(b *backup.Backup, outputDir string, data interface{}, opts ExportOptions) error
}

// Registry of all available extractors
var extractors = map[string]Extractor{
	"messages":    &MessagesExtractor{},
	"contacts":    &ContactsExtractor{},
	"photos":      &PhotosExtractor{},
	"calls":       &CallHistoryExtractor{},
	"notes":       &NotesExtractor{},
	"safari":      &SafariExtractor{},
	"calendar":    &CalendarExtractor{},
	"voicemail":   &VoicemailExtractor{},
}

// GetExtractors returns extractors for the specified types
// If types is nil or empty, returns all extractors
func GetExtractors(types []string) []Extractor {
	if len(types) == 0 {
		// Return all extractors
		result := make([]Extractor, 0, len(extractors))
		for _, e := range extractors {
			result = append(result, e)
		}
		return result
	}

	result := make([]Extractor, 0, len(types))
	for _, t := range types {
		if e, ok := extractors[t]; ok {
			result = append(result, e)
		}
	}
	return result
}

// ListExtractorTypes returns a list of all available extractor type names
func ListExtractorTypes() []string {
	types := make([]string, 0, len(extractors))
	for name := range extractors {
		types = append(types, name)
	}
	return types
}
