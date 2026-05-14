package acceptinvite

import "errors"

var (
	ErrTokenRequired   = errors.New("token is required")
	ErrAuthRequired    = errors.New("must be authenticated")
	ErrNotFound        = errors.New("invite not found")
	ErrAlreadyUsed     = errors.New("invite already used")
	ErrExpired         = errors.New("invite has expired")
	ErrEmailMismatch   = errors.New("invite was issued for a different email address")
	ErrAlreadyMember   = errors.New("already a member of this organization")
	ErrAccountDisabled = errors.New("account is disabled in this organization")
)
