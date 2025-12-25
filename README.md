# iPhone Backup Extractor

A Go CLI tool for extracting data from iPhone backups on macOS, including **encrypted backups**.

## Features

- **Interactive mode** - Easy guided extraction with backup picker and multi-select options
- **Encrypted backup support** - Full decryption of iOS encrypted backups (iOS 10.2+)
- **Multiple data types** - Messages, contacts, photos, videos, calls, notes, calendar, safari, voicemail
- **Media export** - Exports actual photo/video files, message attachments, and voicemail audio
- **Flexible organization** - Organize media by month, year, or flat structure
- **Multiple output formats** - JSON, CSV, or raw file export

## Quick Start

```bash
# Just run it - interactive mode guides you through everything
./ibe
```

The interactive mode will:
1. Show available backups (with 🔒 for encrypted ones)
2. Prompt for password if needed
3. Let you multi-select what data to extract
4. Choose how to organize media files
5. Extract everything and optionally open the output folder

## Installation

### Prerequisites

- Go 1.21 or later
- macOS (backups are read from `~/Library/Application Support/MobileSync/Backup/`)
- **Full Disk Access** permission for Terminal (System Settings → Privacy & Security → Full Disk Access)

### Build

```bash
git clone https://github.com/aidanhrynda/iPhoneBackupExtractor.git
cd iPhoneBackupExtractor
go build -o ibe ./cmd/ibe/
```

## Usage

### List Available Backups

```bash
./ibe list
```

### Show Backup Info

```bash
./ibe info <backup-id>
```

### Extract Data

```bash
# Extract all data (will prompt for password if encrypted)
./ibe extract <backup-id> -o ./output

# Specify password via file (recommended for special characters)
./ibe extract <backup-id> -o ./output --password-file /path/to/password.txt

# Extract specific data types only
./ibe extract <backup-id> -o ./output --types messages,photos,contacts

# Organize media by year instead of month
./ibe extract <backup-id> -o ./output --organize year

# Flat organization (all files in one folder)
./ibe extract <backup-id> -o ./output --organize flat
```

### Command Options

| Flag | Description |
|------|-------------|
| `-o, --output` | Output directory (required) |
| `-f, --format` | Output format: `json`, `csv`, `raw`, `all` (default: `json`) |
| `-t, --types` | Data types to extract, comma-separated (default: `all`) |
| `--organize` | Media organization: `month`, `year`, or `flat` (default: `month`) |
| `--password-file` | Read password from file (for scripting) |
| `--dry-run` | Show what would be extracted without writing |

> **Note:** For encrypted backups, you'll be prompted for your password automatically. No need to pass it on the command line!

## Supported Data Types

| Type | Description | Media Export |
|------|-------------|--------------|
| `messages` | SMS and iMessage conversations | Attachments (photos, videos, audio) |
| `contacts` | Address book contacts | - |
| `photos` | Photos and videos with metadata | Full resolution files |
| `calls` | Call history | - |
| `notes` | Notes app data | - |
| `safari` | Safari history and bookmarks | - |
| `calendar` | Calendar events | - |
| `voicemail` | Visual voicemail | Audio files (.amr) |

## Output Structure

```
output/
├── messages.json       # Message conversations
├── contacts.json       # Contact information
├── photos.json         # Photo/video metadata
├── calls.json          # Call history
├── notes.json          # Notes
├── safari.json         # Safari history/bookmarks
├── calendar.json       # Calendar events
├── voicemail.json      # Voicemail metadata
├── media/              # Exported photos/videos
│   ├── 2024-01/        # Organized by month (default)
│   ├── 2024-02/
│   └── DCIM/           # Files without date metadata
├── attachments/        # iMessage attachments
└── voicemail_audio/    # Voicemail audio files
```

## Password Handling

For encrypted backups, you'll be prompted securely for your password:

```bash
./ibe extract <backup-id> -o ./output
# Backup is encrypted. Enter password: ********
```

For scripting/automation, use `--password-file` to avoid shell escaping issues:

```bash
./ibe extract <backup-id> -o ./output --password-file /path/to/password.txt
```

## Troubleshooting

### "operation not permitted" Error

Add Terminal to Full Disk Access:
1. Open **System Settings** → **Privacy & Security** → **Full Disk Access**
2. Click **+** and add your terminal application
3. Restart Terminal

Note: Running with `sudo` won't help as it changes the user context.

### Finding Your Backup ID

Run `./ibe list` to see all available backups. The backup ID is the folder name (a long hex string). You can use just the first few characters to identify it.

## Technical Details

### Encryption Support

This tool fully supports iOS encrypted backups by:
1. Parsing the keybag from `Manifest.plist`
2. Deriving keys using PBKDF2 (with double protection for iOS 10.2+)
3. Unwrapping class keys using AES Key Wrap (RFC 3394)
4. Decrypting individual files based on their protection class

### iOS Version Compatibility

Tested with iOS 17.x backups. The tool includes fallback queries for schema differences between iOS versions.
