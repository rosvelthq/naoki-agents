package invite

import "errors"

var (
	ErrTokenRequired          = errors.New("token is required")
	ErrNotFound               = errors.New("invite not found")
	ErrAlreadyUsed            = errors.New("invite already used")
	ErrExpired                = errors.New("invite has expired")
	ErrOrganizationIDRequired = errors.New("organization id is required")
	ErrInviteIDRequired       = errors.New("invitation id is required")
	ErrAuthRequired = errors.New("must be authenticated")
)
