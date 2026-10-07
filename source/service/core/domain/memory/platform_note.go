package memory

import (
	"strings"
	"time"
)

type PlatformKind string

const (
	PlatformRecipe PlatformKind = "RECIPE"
	PlatformFAQ    PlatformKind = "FAQ"
	PlatformRule   PlatformKind = "RULE"
)

type Visibility string

const (
	// VisibilityPrivate notes are for agents only and never reach the UI.
	VisibilityPrivate Visibility = "PRIVATE"
	// VisibilityPublic notes show PublicSummary in the UI.
	VisibilityPublic Visibility = "PUBLIC"
)

type PlatformStatus string

const (
	PlatformActive PlatformStatus = "ACTIVE"
	// PlatformProposed is a note promoted from organizations' lessons that
	// waits for a person at Naoki to commit it as a seed. Agents never read it.
	PlatformProposed PlatformStatus = "PROPOSED"
	PlatformArchived PlatformStatus = "ARCHIVED"
)

// PlatformNote is Naoki's own knowledge. It has no owner: the seeder fills it
// from files in the binary, keyed by SourceKey (the seed file path).
type PlatformNote struct {
	ID            string
	SourceKey     string
	Kind          PlatformKind
	Visibility    Visibility
	PublicSummary string
	Audience      []string
	Tags          []string
	Title         string
	Body          string
	Status        PlatformStatus
	ContentHash   string
	ArchivedAt    *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Validate checks what the table checks, so a bad seed fails a unit test
// instead of a boot.
func (n PlatformNote) Validate() error {
	if strings.TrimSpace(n.SourceKey) == "" {
		return invalid("source key is required")
	}
	switch n.Kind {
	case PlatformRecipe, PlatformFAQ, PlatformRule:
	default:
		return invalid("unknown platform kind %q", n.Kind)
	}
	switch n.Visibility {
	case VisibilityPrivate:
	case VisibilityPublic:
		if strings.TrimSpace(n.PublicSummary) == "" {
			return invalid("public note %q needs a public summary", n.SourceKey)
		}
	default:
		return invalid("unknown visibility %q", n.Visibility)
	}
	if err := checkRange("public summary", n.PublicSummary, 0, PublicSummaryMax); err != nil {
		return err
	}
	if err := checkRange("title", n.Title, TitleMin, TitleMax); err != nil {
		return err
	}
	if err := checkRange("body", n.Body, 1, BodyMax); err != nil {
		return err
	}
	if err := checkTags("audience", n.Audience); err != nil {
		return err
	}
	return checkTags("tags", n.Tags)
}

// ComputeHash hashes everything the seeder compares to decide whether a stored
// note is stale: any change to what the note says or how it is shown changes it.
func (n PlatformNote) ComputeHash() string {
	return ContentHash(
		string(n.Kind), string(n.Visibility), n.PublicSummary,
		strings.Join(n.Audience, ","), strings.Join(n.Tags, ","),
		n.Title, n.Body,
	)
}
