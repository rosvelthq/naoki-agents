package vcs

import (
	"fmt"
	"time"
)

// ProviderKind identifies a VCS platform.
type ProviderKind string

const (
	ProviderGitHub    ProviderKind = "GITHUB"
	ProviderGitLab    ProviderKind = "GITLAB"
	ProviderBitbucket ProviderKind = "BITBUCKET"
)

var validProviders = map[ProviderKind]bool{
	ProviderGitHub:    true,
	ProviderGitLab:    true,
	ProviderBitbucket: true,
}

// ValidProviders returns every known [ProviderKind] so callers can iterate
// without importing provider-specific packages.
func ValidProviders() []ProviderKind {
	return []ProviderKind{ProviderGitHub, ProviderGitLab, ProviderBitbucket}
}

// ParseProviderKind validates and returns a ProviderKind from a raw string.
func ParseProviderKind(s string) (ProviderKind, error) {
	p := ProviderKind(s)
	if !validProviders[p] {
		return "", fmt.Errorf("invalid VCS provider: %q", s)
	}
	return p, nil
}

// AccountType is the kind of provider account that owns an installation.
type AccountType string

const (
	AccountTypeUser         AccountType = "User"
	AccountTypeOrganization AccountType = "Organization"
)

// InstallationStatus reflects the lifecycle of an installation as known by the
// provider. Maintained via the install callback and webhook events (plan 03).
type InstallationStatus string

const (
	InstallationStatusActive    InstallationStatus = "active"
	InstallationStatusSuspended InstallationStatus = "suspended"
	InstallationStatusDeleted   InstallationStatus = "deleted"
)

// Installation is the global, platform-scoped record of a VCS App install.
// It is created from data the provider returned (callback or webhook) — never
// from client-supplied identifiers. The organization-aware link between an
// installation's repos and a Naoki project lives in a separate table.
type Installation struct {
	ID                string
	Provider          ProviderKind
	InstallationRID   string // provider-native install id (numeric for GitHub) — the remote id
	AccountRID        int64  // provider-native account id (verified server-side) — the remote id
	AccountLogin      string
	AccountType       AccountType
	Status            InstallationStatus
	InstalledByUserID *string // Naoki account id of the user who initiated the flow, if known
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
