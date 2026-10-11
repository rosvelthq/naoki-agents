package output

import "context"

// KeyWrapper issues and unwraps data keys under a master key it never
// releases (AWS KMS in the cloud, a configured key on local and self-hosted
// installs). Callers keep only the wrapped form at rest.
type KeyWrapper interface {
	// NewDataKey returns a fresh 32-byte data key, the same key wrapped under
	// the master key, and the reference of the master key that wrapped it.
	NewDataKey(ctx context.Context) (plaintext, wrapped []byte, keyRef string, err error)

	// Unwrap returns the data key that wrapped was made from.
	Unwrap(ctx context.Context, wrapped []byte, keyRef string) ([]byte, error)

	// Name identifies the wrapper in storage ("aws-kms", "local").
	Name() string
}

// OrgDataKey is an organization's data key as stored: wrapped, never plain.
type OrgDataKey struct {
	OrganizationID string
	WrappedKey     []byte
	Wrapper        string
	KeyRef         string
	Version        int
}

// OrgDataKeyRepository stores one wrapped data key per organization.
type OrgDataKeyRepository interface {
	// Get returns the organization's key, or nil when it has none yet.
	Get(ctx context.Context, organizationID string) (*OrgDataKey, error)

	// Create stores key unless the organization already has one; the caller
	// re-reads after a false return (another request created it first).
	Create(ctx context.Context, key OrgDataKey) (created bool, err error)
}
