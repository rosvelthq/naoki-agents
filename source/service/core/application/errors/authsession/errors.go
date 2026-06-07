// Package authsession holds session/auth flow errors surfaced by identity use cases.
package authsession

import "errors"

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrProvisionFailed    = errors.New("session provision failed")
)
