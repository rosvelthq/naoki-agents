package organization

import "errors"

var (
	ErrAlreadyMember                   = errors.New("already a member of this organization")
	ErrAccountDisabled                 = errors.New("account is disabled in this organization")
	ErrOrganizationNotFound            = errors.New("organization not found")
	ErrMemberNotFound                  = errors.New("member not found")
	ErrMustAssignRoleWhenRemovingOwner = errors.New("must assign a role when removing owner status")
	ErrCannotRemoveLastOwner           = errors.New("cannot remove the last owner")
)
