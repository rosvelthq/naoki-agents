// Package integration defines provider-neutral integration identities and output references.
package integration

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Provider string

const ProviderSupabase Provider = "supabase"

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func ValidSlug(value string) bool { return slugPattern.MatchString(value) }

type Resource struct {
	ID                 string
	OrganizationID     string
	ProjectID          string
	Provider           Provider
	Slug               string
	Enabled            bool
	CreatedByAccountID string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (r Resource) Validate() error {
	if r.ProjectID == "" {
		return fmt.Errorf("project_id is required")
	}
	if r.Provider != ProviderSupabase {
		return fmt.Errorf("unsupported integration provider %q", r.Provider)
	}
	if !ValidSlug(r.Slug) {
		return fmt.Errorf("invalid integration slug %q", r.Slug)
	}
	return nil
}

type OutputDescriptor struct {
	Key            string
	Label          string
	Sensitive      bool
	RequiresTicket bool
}

type Reference struct {
	Ordinal      int
	ResourceID   string
	ResourceSlug string
	Provider     Provider
	OutputKey    string
	Sensitive    bool
}

func CanonicalName(slug, output string) (string, error) {
	if !ValidSlug(slug) || !ValidSlug(output) {
		return "", fmt.Errorf("invalid integration reference int.%s.%s", slug, output)
	}
	normalize := func(value string) string {
		return strings.ToUpper(strings.ReplaceAll(value, "-", "_"))
	}
	return "INT__" + normalize(slug) + "__" + normalize(output), nil
}
