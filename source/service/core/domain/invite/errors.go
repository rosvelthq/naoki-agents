package invite

import "errors"

var (
	ErrNotFound     = errors.New("invite not found")
	ErrAlreadyUsed  = errors.New("invite already used")
	ErrExpired      = errors.New("invite has expired")
	ErrAuthRequired = errors.New("must be authenticated")
)
