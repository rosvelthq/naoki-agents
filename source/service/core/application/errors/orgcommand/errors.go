// Package orgcommand holds command/input validation errors for organization use cases.
package orgcommand

import "errors"

var (
	ErrOrganizationIDRequired = errors.New("organization id is required")
	ErrAccountIDRequired      = errors.New("account id is required")
	ErrNameRequired           = errors.New("name is required")
	ErrEmailRequired          = errors.New("email is required")
	ErrMemberIDsRequired      = errors.New("organization id and account id are required")
	ErrNamespaceLength        = errors.New("namespace must be 3-64 characters")
	ErrNamespaceFormat        = errors.New("namespace must be alphanumeric, lowercase, hyphens only")
	ErrUnknownRole            = errors.New("unknown role")
	ErrMemberRoleNotFound     = errors.New("member role not found")
)
