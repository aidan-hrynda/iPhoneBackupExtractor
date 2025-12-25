package extract

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/aidanhrynda/iPhoneBackupExtractor/internal/backup"
)

// ContactsExtractor extracts contacts data
type ContactsExtractor struct{}

func (e *ContactsExtractor) Name() string        { return "contacts" }
func (e *ContactsExtractor) Description() string { return "Address book contacts" }

// Contact represents a contact entry
type Contact struct {
	ID           int64          `json:"id"`
	FirstName    string         `json:"first_name,omitempty"`
	LastName     string         `json:"last_name,omitempty"`
	MiddleName   string         `json:"middle_name,omitempty"`
	Nickname     string         `json:"nickname,omitempty"`
	Organization string         `json:"organization,omitempty"`
	Department   string         `json:"department,omitempty"`
	JobTitle     string         `json:"job_title,omitempty"`
	Birthday     string         `json:"birthday,omitempty"`
	Note         string         `json:"note,omitempty"`
	PhoneNumbers []PhoneNumber  `json:"phone_numbers,omitempty"`
	Emails       []EmailAddress `json:"emails,omitempty"`
	Addresses    []Address      `json:"addresses,omitempty"`
	URLs         []URL          `json:"urls,omitempty"`
	CreatedDate  time.Time      `json:"created_date"`
	ModifiedDate time.Time      `json:"modified_date"`
}

// PhoneNumber represents a contact's phone number
type PhoneNumber struct {
	Label  string `json:"label"`
	Number string `json:"number"`
}

// EmailAddress represents a contact's email
type EmailAddress struct {
	Label string `json:"label"`
	Email string `json:"email"`
}

// Address represents a contact's physical address
type Address struct {
	Label   string `json:"label"`
	Street  string `json:"street,omitempty"`
	City    string `json:"city,omitempty"`
	State   string `json:"state,omitempty"`
	ZipCode string `json:"zip_code,omitempty"`
	Country string `json:"country,omitempty"`
}

// URL represents a contact's URL
type URL struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// ContactsData is the complete contacts export
type ContactsData struct {
	ExportDate    time.Time `json:"export_date"`
	TotalContacts int       `json:"total_contacts"`
	Contacts      []Contact `json:"contacts"`
}

func (e *ContactsExtractor) Extract(b *backup.Backup) (interface{}, error) {
	// Get the AddressBook database
	abData, err := b.GetFileByPath("HomeDomain", "Library/AddressBook/AddressBook.sqlitedb")
	if err != nil {
		return nil, fmt.Errorf("failed to get AddressBook.sqlitedb: %w", err)
	}

	// Write to temp file for SQLite
	tmpFile, err := os.CreateTemp("", "addressbook-*.db")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.Write(abData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("failed to open AddressBook.sqlitedb: %w", err)
	}
	defer db.Close()

	return extractContacts(db)
}

func extractContacts(db *sql.DB) (*ContactsData, error) {
	data := &ContactsData{
		ExportDate: time.Now(),
		Contacts:   make([]Contact, 0),
	}

	rows, err := db.Query(`
		SELECT
			ROWID,
			COALESCE(First, ''),
			COALESCE(Last, ''),
			COALESCE(Middle, ''),
			COALESCE(Nickname, ''),
			COALESCE(Organization, ''),
			COALESCE(Department, ''),
			COALESCE(JobTitle, ''),
			COALESCE(Birthday, ''),
			COALESCE(Note, ''),
			CreationDate,
			ModificationDate
		FROM ABPerson
		ORDER BY Last, First
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query contacts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c Contact
		var createdFloat, modifiedFloat float64

		err := rows.Scan(
			&c.ID,
			&c.FirstName,
			&c.LastName,
			&c.MiddleName,
			&c.Nickname,
			&c.Organization,
			&c.Department,
			&c.JobTitle,
			&c.Birthday,
			&c.Note,
			&createdFloat,
			&modifiedFloat,
		)
		if err != nil {
			continue
		}

		c.CreatedDate = appleTimestampToTime(int64(createdFloat))
		c.ModifiedDate = appleTimestampToTime(int64(modifiedFloat))

		// Get phone numbers
		c.PhoneNumbers, _ = getPhoneNumbers(db, c.ID)

		// Get emails
		c.Emails, _ = getEmails(db, c.ID)

		// Get addresses
		c.Addresses, _ = getAddresses(db, c.ID)

		// Get URLs
		c.URLs, _ = getURLs(db, c.ID)

		data.Contacts = append(data.Contacts, c)
	}

	data.TotalContacts = len(data.Contacts)
	return data, rows.Err()
}

func getPhoneNumbers(db *sql.DB, personID int64) ([]PhoneNumber, error) {
	rows, err := db.Query(`
		SELECT
			COALESCE(label, 'other'),
			value
		FROM ABMultiValue
		WHERE record_id = ? AND property = 3
	`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var numbers []PhoneNumber
	for rows.Next() {
		var pn PhoneNumber
		if err := rows.Scan(&pn.Label, &pn.Number); err != nil {
			continue
		}
		pn.Label = cleanLabel(pn.Label)
		numbers = append(numbers, pn)
	}
	return numbers, rows.Err()
}

func getEmails(db *sql.DB, personID int64) ([]EmailAddress, error) {
	rows, err := db.Query(`
		SELECT
			COALESCE(label, 'other'),
			value
		FROM ABMultiValue
		WHERE record_id = ? AND property = 4
	`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var emails []EmailAddress
	for rows.Next() {
		var e EmailAddress
		if err := rows.Scan(&e.Label, &e.Email); err != nil {
			continue
		}
		e.Label = cleanLabel(e.Label)
		emails = append(emails, e)
	}
	return emails, rows.Err()
}

func getAddresses(db *sql.DB, personID int64) ([]Address, error) {
	rows, err := db.Query(`
		SELECT
			COALESCE(mv.label, 'other'),
			COALESCE(mvv.key, ''),
			COALESCE(mvv.value, '')
		FROM ABMultiValue mv
		JOIN ABMultiValueEntry mvv ON mv.UID = mvv.parent_id
		WHERE mv.record_id = ? AND mv.property = 5
	`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	addrMap := make(map[string]*Address)
	for rows.Next() {
		var label, key, value string
		if err := rows.Scan(&label, &key, &value); err != nil {
			continue
		}

		label = cleanLabel(label)
		if _, ok := addrMap[label]; !ok {
			addrMap[label] = &Address{Label: label}
		}

		addr := addrMap[label]
		switch key {
		case "Street":
			addr.Street = value
		case "City":
			addr.City = value
		case "State":
			addr.State = value
		case "ZIP":
			addr.ZipCode = value
		case "Country":
			addr.Country = value
		}
	}

	addresses := make([]Address, 0, len(addrMap))
	for _, a := range addrMap {
		addresses = append(addresses, *a)
	}
	return addresses, rows.Err()
}

func getURLs(db *sql.DB, personID int64) ([]URL, error) {
	rows, err := db.Query(`
		SELECT
			COALESCE(label, 'other'),
			value
		FROM ABMultiValue
		WHERE record_id = ? AND property = 22
	`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var urls []URL
	for rows.Next() {
		var u URL
		if err := rows.Scan(&u.Label, &u.URL); err != nil {
			continue
		}
		u.Label = cleanLabel(u.Label)
		urls = append(urls, u)
	}
	return urls, rows.Err()
}

// cleanLabel converts iOS internal labels to readable ones
func cleanLabel(label string) string {
	// Remove _$!<...>!$_ wrapper
	if len(label) > 8 && label[:4] == "_$!<" && label[len(label)-4:] == ">!$_" {
		return label[4 : len(label)-4]
	}
	return label
}
