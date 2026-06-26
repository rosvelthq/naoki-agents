package chat

import "errors"

var (
	ErrNotFound            = errors.New("chat conversation not found")
	ErrBusy                = errors.New("chat conversation busy")
	ErrInvalid             = errors.New("invalid chat data")
	ErrProviderUnavailable = errors.New("chat model provider unavailable")
)
