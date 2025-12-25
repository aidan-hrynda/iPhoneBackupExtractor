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

// PhotosExtractor extracts photos and videos
type PhotosExtractor struct{}

func (e *PhotosExtractor) Name() string        { return "photos" }
func (e *PhotosExtractor) Description() string { return "Photos and videos with metadata" }

// Photo represents a photo or video
type Photo struct {
	ID           int64     `json:"id"`
	Filename     string    `json:"filename"`
	Directory    string    `json:"directory"`
	MediaType    string    `json:"media_type"` // photo, video
	Width        int       `json:"width,omitempty"`
	Height       int       `json:"height,omitempty"`
	Duration     float64   `json:"duration,omitempty"` // for videos
	DateCreated  time.Time `json:"date_created"`
	DateModified time.Time `json:"date_modified"`
	Latitude     float64   `json:"latitude,omitempty"`
	Longitude    float64   `json:"longitude,omitempty"`
	IsFavorite   bool      `json:"is_favorite"`
	IsHidden     bool      `json:"is_hidden"`
	FileSize     int64     `json:"file_size"`
	ExportPath   string    `json:"export_path,omitempty"` // Path where file was exported
}

// PhotosData is the complete photos export
type PhotosData struct {
	ExportDate  time.Time `json:"export_date"`
	TotalPhotos int       `json:"total_photos"`
	TotalVideos int       `json:"total_videos"`
	Photos      []Photo   `json:"photos"`
}

func (e *PhotosExtractor) Extract(b *backup.Backup) (interface{}, error) {
	// Get the Photos database
	photosData, err := b.GetFileByPath("CameraRollDomain", "Media/PhotoData/Photos.sqlite")
	if err != nil {
		return nil, fmt.Errorf("failed to get Photos.sqlite: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "photos-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(photosData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open Photos.sqlite: %w", err)
	}
	defer db.Close()

	return extractPhotos(db, b)
}

func extractPhotos(db *sql.DB, b *backup.Backup) (*PhotosData, error) {
	data := &PhotosData{
		ExportDate: time.Now(),
		Photos:     make([]Photo, 0),
	}

	// Query for all assets
	rows, err := db.Query(`
		SELECT
			ZASSET.Z_PK,
			COALESCE(ZASSET.ZFILENAME, ''),
			COALESCE(ZASSET.ZDIRECTORY, ''),
			ZASSET.ZKIND,
			COALESCE(ZASSET.ZWIDTH, 0),
			COALESCE(ZASSET.ZHEIGHT, 0),
			COALESCE(ZASSET.ZDURATION, 0),
			ZASSET.ZDATECREATED,
			ZASSET.ZMODIFICATIONDATE,
			COALESCE(ZASSET.ZLATITUDE, 0),
			COALESCE(ZASSET.ZLONGITUDE, 0),
			COALESCE(ZASSET.ZFAVORITE, 0),
			COALESCE(ZASSET.ZHIDDEN, 0),
			COALESCE(ZADDITIONALASSETATTRIBUTES.ZORIGINALFILESIZE, 0)
		FROM ZASSET
		LEFT JOIN ZADDITIONALASSETATTRIBUTES ON ZASSET.Z_PK = ZADDITIONALASSETATTRIBUTES.ZASSET
		ORDER BY ZASSET.ZDATECREATED DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query photos: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var p Photo
		var kind int
		var dateCreated, dateModified float64
		var favorite, hidden int

		err := rows.Scan(
			&p.ID,
			&p.Filename,
			&p.Directory,
			&kind,
			&p.Width,
			&p.Height,
			&p.Duration,
			&dateCreated,
			&dateModified,
			&p.Latitude,
			&p.Longitude,
			&favorite,
			&hidden,
			&p.FileSize,
		)
		if err != nil {
			continue
		}

		// Determine media type
		if kind == 1 {
			p.MediaType = "video"
			data.TotalVideos++
		} else {
			p.MediaType = "photo"
			data.TotalPhotos++
		}

		p.DateCreated = appleTimestampToTime(int64(dateCreated))
		p.DateModified = appleTimestampToTime(int64(dateModified))
		p.IsFavorite = favorite == 1
		p.IsHidden = hidden == 1

		data.Photos = append(data.Photos, p)
	}

	return data, rows.Err()
}

// ExportMedia implements MediaExtractor interface - exports actual photo/video files
func (e *PhotosExtractor) ExportMedia(b *backup.Backup, outputDir string, data interface{}, opts ExportOptions) error {
	photosData, ok := data.(*PhotosData)
	if !ok {
		return fmt.Errorf("invalid data type for photos export")
	}

	mdb := b.GetManifestDB()
	if mdb == nil {
		return fmt.Errorf("manifest database not loaded")
	}

	photosDir := filepath.Join(outputDir, "media")
	if err := os.MkdirAll(photosDir, 0755); err != nil {
		return fmt.Errorf("failed to create media directory: %w", err)
	}

	// Track exported files to avoid duplicates
	exportedFiles := make(map[string]bool)
	exported := 0

	for i := range photosData.Photos {
		p := &photosData.Photos[i]

		if p.Filename == "" {
			continue
		}

		// Find the file in the manifest - try different paths
		var mf *backup.ManifestFile

		// Try direct DCIM path (most common)
		if p.Directory != "" {
			mf = mdb.FindFile("CameraRollDomain", "Media/DCIM/"+p.Directory+"/"+p.Filename)
		}

		// Try with 100APPLE default folder
		if mf == nil {
			mf = mdb.FindFile("CameraRollDomain", "Media/DCIM/100APPLE/"+p.Filename)
		}

		// Try PhotoData CPLAssets path
		if mf == nil && p.Directory != "" {
			mf = mdb.FindFile("CameraRollDomain", "Media/PhotoData/CPLAssets/"+p.Directory+"/"+p.Filename)
		}

		if mf == nil {
			continue
		}

		// Get the file data
		fileData, err := b.GetFile(mf)
		if err != nil {
			continue
		}

		// Determine export directory based on organize option
		var exportDir string
		switch opts.Organize {
		case "year":
			exportDir = filepath.Join(photosDir, p.DateCreated.Format("2006"))
		case "flat":
			exportDir = photosDir
		default: // "month"
			exportDir = filepath.Join(photosDir, p.DateCreated.Format("2006-01"))
		}

		if err := os.MkdirAll(exportDir, 0755); err != nil {
			continue
		}

		// Write the file
		exportPath := filepath.Join(exportDir, p.Filename)
		if err := os.WriteFile(exportPath, fileData, 0644); err != nil {
			continue
		}

		p.ExportPath = exportPath
		exportedFiles[p.Filename] = true
		exported++
	}

	// Also export all files directly from DCIM folder
	dcimFiles := mdb.ListFiles("CameraRollDomain", "Media/DCIM/")
	for _, mf := range dcimFiles {
		filename := filepath.Base(mf.RelativePath)

		// Skip if already exported
		if exportedFiles[filename] {
			continue
		}

		// Skip non-media files
		ext := strings.ToLower(filepath.Ext(filename))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".heic" && ext != ".png" && ext != ".mov" && ext != ".mp4" {
			continue
		}

		fileData, err := b.GetFile(mf)
		if err != nil {
			continue
		}

		// For DCIM files without metadata, use flat "DCIM" folder or root based on organize
		var exportDir string
		if opts.Organize == "flat" {
			exportDir = photosDir
		} else {
			exportDir = filepath.Join(photosDir, "DCIM")
		}

		if err := os.MkdirAll(exportDir, 0755); err != nil {
			continue
		}

		exportPath := filepath.Join(exportDir, filename)
		if _, err := os.Stat(exportPath); err == nil {
			continue // Skip if already exists
		}

		if err := os.WriteFile(exportPath, fileData, 0644); err != nil {
			continue
		}
		exportedFiles[filename] = true
		exported++
	}

	fmt.Printf("  Exported %d media files to %s\n", exported, photosDir)
	return nil
}
