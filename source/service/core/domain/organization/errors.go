package organization

import "errors"

var (
	ErrAlreadyMember   = errors.New("already a member of this organization")
	ErrAccountDisabled = errors.New("account is disabled in this organization")
)
