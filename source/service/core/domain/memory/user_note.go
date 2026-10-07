package memory

import (
	"strings"
	"time"
	"unicode/utf8"
)

// ProfileKey names a structured field of how a person wants to be spoken to.
// A UserNote with no key is a free note.
type ProfileKey string

const (
	KeyTechnicalLevel ProfileKey = "technical_level"
	KeyDetails        ProfileKey = "details"
	KeyAddress        ProfileKey = "address"
	KeyLanguage       ProfileKey = "language"
	KeyLength         ProfileKey = "length"
)

type UserNoteOrigin string

const (
	UserOriginUser  UserNoteOrigin = "USER"
	UserOriginAgent UserNoteOrigin = "AGENT"
)

const (
	UserNoteMax      = 200
	FreeUserNotesMax = 10
	LanguageMax      = 16
)

// UserNote is one thing the assistant knows about how to talk to one person.
type UserNote struct {
	ID        string
	AccountID string
	// Key is empty for a free note.
	Key       ProfileKey
	Body      string
	Origin    UserNoteOrigin
	CreatedAt time.Time
	UpdatedAt time.Time
}

// profileEnums are the values each enum key accepts. They are the values the
// API speaks too (GET/PUT /v1/me/memory).
var profileEnums = map[ProfileKey][]string{
	KeyTechnicalLevel: {"NON_TECHNICAL", "MIXED", "TECHNICAL"},
	KeyDetails:        {"OUTCOME_ONLY", "WITH_DETAILS"},
	KeyAddress:        {"INFORMAL", "FORMAL"},
	KeyLength:         {"SHORT", "DETAILED"},
}

// IsProfileKey reports whether key names one of the profile fields.
func IsProfileKey(key ProfileKey) bool {
	switch key {
	case KeyTechnicalLevel, KeyDetails, KeyAddress, KeyLanguage, KeyLength:
		return true
	}
	return false
}

// ProfileValues returns the values an enum key accepts, or nil for a free-text
// key (language) or an unknown one.
func ProfileValues(key ProfileKey) []string {
	return append([]string(nil), profileEnums[key]...)
}

// Validate checks the body against the key: enum keys accept only their
// values (ProfileValues), language is a short free code such as "es".
func (n UserNote) Validate() error {
	if strings.TrimSpace(n.AccountID) == "" {
		return invalid("account is required")
	}
	switch n.Origin {
	case UserOriginUser, UserOriginAgent:
	default:
		return invalid("unknown note origin %q", n.Origin)
	}
	if err := checkRange("body", n.Body, 1, UserNoteMax); err != nil {
		return err
	}
	switch n.Key {
	case "":
	case KeyLanguage:
		if utf8.RuneCountInString(n.Body) > LanguageMax {
			return invalid("language is longer than %d characters", LanguageMax)
		}
	case KeyTechnicalLevel, KeyDetails, KeyAddress, KeyLength:
		for _, v := range profileEnums[n.Key] {
			if n.Body == v {
				return nil
			}
		}
		return invalid("%s does not accept %q", n.Key, n.Body)
	default:
		return invalid("unknown profile key %q", n.Key)
	}
	return nil
}

// UserProfile is the person's notes folded into the shape a prompt uses. An
// empty field means unknown.
type UserProfile struct {
	TechnicalLevel string
	Details        string
	Address        string
	Language       string
	Length         string
	Notes          []string
}

// Empty reports that nothing is known about the person.
func (p UserProfile) Empty() bool {
	return p.TechnicalLevel == "" && p.Details == "" && p.Address == "" &&
		p.Language == "" && p.Length == "" && len(p.Notes) == 0
}

// ProfileFromNotes folds notes into a profile, oldest free note first.
func ProfileFromNotes(notes []UserNote) UserProfile {
	var p UserProfile
	for _, n := range notes {
		switch n.Key {
		case KeyTechnicalLevel:
			p.TechnicalLevel = n.Body
		case KeyDetails:
			p.Details = n.Body
		case KeyAddress:
			p.Address = n.Body
		case KeyLanguage:
			p.Language = n.Body
		case KeyLength:
			p.Length = n.Body
		case "":
			p.Notes = append(p.Notes, n.Body)
		}
	}
	return p
}
