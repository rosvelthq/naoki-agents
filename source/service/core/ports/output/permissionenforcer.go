package output

import "context"

var (
	ErrForbidden        = &PermissionError{Reason: "forbidden"}
	ErrProjectNotFound  = &PermissionError{Reason: "project not found"}
)

type PermissionError struct {
	Reason string
}

func (e *PermissionError) Error() string {
	return "permission denied: " + e.Reason
}

type PermissionEnforcer interface {
	// Can asserts the account has permission in the organization.
	// Returns nil if allowed, or an error describing why access was denied.
	Can(ctx context.Context, accountID, organizationID, resource, action string) error

	// CanInProject asserts the account has permission in the project.
	CanInProject(ctx context.Context, accountID, projectID, resource, action string) error

	// IsOwner returns true if the account is an organization owner.
	IsOwner(ctx context.Context, accountID, organizationID string) (bool, error)
}
