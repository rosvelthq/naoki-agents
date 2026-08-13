// Package variable is the unified configure store for project runtime injection.
//
// Configure unit: (organization, project, repository) × name × value_target,
// with independent values per target and optional ticket overlays.
package variable

import (
	"fmt"
	"time"

	"naokiagents/service/core/domain/integration"
)

// ValueTarget is the Vercel-like value bucket.
type ValueTarget string

const (
	ValueTargetDevelopment ValueTarget = "development"
	ValueTargetPreview     ValueTarget = "preview"
	ValueTargetProduction  ValueTarget = "production"
)

// RunMode selects which NAOKIFILE scripts boot uses.
type RunMode string

type SourceKind string

const (
	SourceKindLiteral             SourceKind = "literal"
	SourceKindVaultSecret         SourceKind = "vault_secret"
	SourceKindIntegrationTemplate SourceKind = "integration_template"
)

const (
	RunModeRun        RunMode = "run"
	RunModeBuildStart RunMode = "build_start"
)

// Variable is one configured key for a linked repository × value_target.
type Variable struct {
	ID             string
	OrganizationID string
	ProjectID      string
	RepositoryID   string
	Name           string
	// ValueTarget is this row's target (development|preview|production).
	ValueTarget ValueTarget
	Sensitive   bool
	SourceKind  SourceKind
	// Value is set only when Sensitive is false.
	Value string
	// Reference / Ciphertext / KeyID are set only when Sensitive is true.
	// Ciphertext is adapter-owned at rest; list/metadata paths leave it nil.
	Reference             string
	Ciphertext            []byte
	KeyID                 string
	IntegrationReferences []integration.Reference
	// ValueTargets is retained for upsert input / list hydration convenience
	// (typically []{ValueTarget} for a single row).
	ValueTargets []ValueTarget
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ResolutionPlan preserves templates and structured integration references
// until the application layer has selected the exact ticket environment.
type ResolutionPlan struct {
	Variables []Variable
}

// Overlay is a per-ticket override/add for one (repo, name, target).
type Overlay struct {
	ID             string
	OrganizationID string
	TicketID       string
	RepositoryID   string
	Name           string
	ValueTarget    ValueTarget
	Sensitive      bool
	Value          string
	Reference      string
	Ciphertext     []byte
	KeyID          string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// ParseValueTarget validates a value_target string.
func ParseValueTarget(s string) (ValueTarget, error) {
	switch ValueTarget(s) {
	case ValueTargetDevelopment, ValueTargetPreview, ValueTargetProduction:
		return ValueTarget(s), nil
	default:
		return "", fmt.Errorf("invalid value_target %q", s)
	}
}

// ParseRunMode validates a run_mode string.
func ParseRunMode(s string) (RunMode, error) {
	switch RunMode(s) {
	case RunModeRun, RunModeBuildStart:
		return RunMode(s), nil
	default:
		return "", fmt.Errorf("invalid run_mode %q", s)
	}
}

// ValidName reports whether name matches shell-style env identifiers.
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_') {
				return false
			}
			continue
		}
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

// ErrSensitiveOneWay is returned when an upsert tries to clear Sensitive.
var ErrSensitiveOneWay = fmt.Errorf("sensitive flag is one-way: delete and re-add to change")

// ErrRepositoryNotLinked is returned when the repository is not linked to the project.
var ErrRepositoryNotLinked = fmt.Errorf("repository is not linked to project")

// ValidateStoreShape checks xor between plaintext and vault fields.
func ValidateStoreShape(sensitive bool, value, reference string, ciphertext []byte, keyID string) error {
	if !sensitive {
		if value == "" {
			return fmt.Errorf("non-sensitive variable requires value")
		}
		if reference != "" || len(ciphertext) > 0 || keyID != "" {
			return fmt.Errorf("non-sensitive variable must not carry vault fields")
		}
		return nil
	}
	if value != "" {
		return fmt.Errorf("sensitive variable must not carry plaintext value")
	}
	if reference == "" || keyID == "" {
		return fmt.Errorf("sensitive variable requires reference and key_id")
	}
	return nil
}
