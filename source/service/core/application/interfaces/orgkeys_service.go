package interfaces

import "context"

// OrgKeysService encrypts an organization's secrets with that organization's
// own data key. Sealed values only open for the organization that sealed them.
type OrgKeysService interface {
	Seal(ctx context.Context, organizationID string, plaintext []byte) ([]byte, error)
	Open(ctx context.Context, organizationID string, sealed []byte) ([]byte, error)
}
