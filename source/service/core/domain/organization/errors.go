package organization

import "errors"

var (
	ErrAlreadyMember                   = errors.New("already a member of this organization")
	ErrAccountDisabled                 = errors.New("account is disabled in this organization")
	ErrOrganizationNotFound            = errors.New("organization not found")
	ErrMemberNotFound                  = errors.New("member not found")
	ErrMustAssignRoleWhenRemovingOwner = errors.New("must assign a role when removing owner status")
	ErrCannotRemoveLastOwner           = errors.New("cannot remove the last owner")
	ErrAgentNotFound                   = errors.New("agent not found")
	ErrAgentNotActive                  = errors.New("agent is not active")
	ErrSkillNotFound                   = errors.New("skill not found")
	ErrDirectiveNotFound               = errors.New("directive not found")
	ErrCatalogNameTaken                = errors.New("catalog resource name already exists in this organization")
)
