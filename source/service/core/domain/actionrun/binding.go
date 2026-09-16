package actionrun

import "time"

// Binding is a per-project on/off override for a platform Action kind.
type Binding struct {
	OrganizationID string
	ProjectID      string
	ActionKind     ActionKind
	Enabled        bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CatalogEntry is a platform-owned Action definition (not user-authored YAML).
type CatalogEntry struct {
	Kind            ActionKind
	Title           string
	Description     string
	Trigger         string
	DefaultEnabled  bool
}

// Catalog is the Actions users can enable on a project.
func Catalog() []CatalogEntry {
	return []CatalogEntry{
		{
			Kind:           ActionKindSupabaseOnMerge,
			Title:          "Apply Supabase migrations on merge",
			Description:    "After a ticket accept/publish merges its PR, apply supabase/migrations from the default branch to the linked Supabase project.",
			Trigger:        "ticket.merge (publish/accept)",
			DefaultEnabled: true,
		},
	}
}
