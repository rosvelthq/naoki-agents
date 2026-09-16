// Package supabaseintegration contains Supabase-specific integration state.
package supabaseintegration

import "time"

type Connection struct {
	ID                     string     `json:"id"`
	OrganizationID         string     `json:"organization_id"`
	DisplayName            string     `json:"display_name"`
	ConfiguredByAccountID  string     `json:"configured_by_account_id"`
	RemotePrincipalID      string     `json:"remote_principal_id,omitempty"`
	RemotePrincipalDisplay string     `json:"remote_principal_display,omitempty"`
	GrantedScopes          []string   `json:"granted_scopes"`
	AccessExpiresAt        *time.Time `json:"access_expires_at,omitempty"`
	RevokedAt              *time.Time `json:"revoked_at,omitempty"`
	DisconnectedAt         *time.Time `json:"disconnected_at,omitempty"`
	LastCheckedAt          *time.Time `json:"last_checked_at,omitempty"`
	LastErrorCode          string     `json:"last_error_code,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

type OAuthState struct {
	ID             string
	OrganizationID string
	AccountID      string
	ConnectionID   string
	Intent         string
	DisplayName    string
	ReturnPath     string
	ExpiresAt      time.Time
	ConsumedAt     *time.Time
}

type TokenSet struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	Scope        string
	ExpiresIn    time.Duration
}

type RemoteOrganization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type RemoteProject struct {
	ID             string `json:"id"`
	Ref            string `json:"ref"`
	Name           string `json:"name"`
	OrganizationID string `json:"organization_id"`
	Region         string `json:"region"`
	Status         string `json:"status"`
}

type ProjectLink struct {
	ID                     string     `json:"id"`
	OrganizationID         string     `json:"organization_id"`
	ProjectID              string     `json:"project_id"`
	IntegrationResourceID  string     `json:"integration_resource_id"`
	ResourceSlug           string     `json:"resource_slug"`
	ConnectionID           string     `json:"connection_id"`
	ConnectionDisplayName  string     `json:"connection_display_name"`
	RemoteOrganizationID   string     `json:"remote_organization_id"`
	RemoteOrganizationName string     `json:"remote_organization_name"`
	RemoteProjectID        string     `json:"remote_project_id"`
	RemoteProjectName      string     `json:"remote_project_name"`
	Enabled                bool       `json:"enabled"`
	LastVerifiedAt         *time.Time `json:"last_verified_at,omitempty"`
	LastErrorCode          string     `json:"last_error_code,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

type Assignment struct {
	ID                    string
	OrganizationID        string
	ProjectID             string
	IntegrationResourceID string
	ProjectLinkID         string
	TicketID              string
	Status                string
	EnvironmentID         string
	BranchID              string
	BranchName            string
	LastErrorCode         string
	CreatedAt             time.Time
	UpdatedAt             time.Time
	ReadyAt               *time.Time
}

type Branch struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	ProjectRef       string `json:"project_ref"`
	ParentProjectRef string `json:"parent_project_ref"`
	Status           string `json:"status"`
	PreviewStatus    string `json:"preview_project_status"`
}

type APIKey struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	APIKey string `json:"api_key"`
	Prefix string `json:"prefix"`
}

type BranchConfig struct {
	Ref    string `json:"ref"`
	Status string `json:"status"`
	DBHost string `json:"db_host"`
	DBPort int    `json:"db_port"`
	DBUser string `json:"db_user"`
	DBPass string `json:"db_pass"`
}

// AppliedMigration is one entry from Management API migration history.
type AppliedMigration struct {
	Version string `json:"version"`
	Name    string `json:"name"`
}
