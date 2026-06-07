// Package invitecommand holds command/input validation errors for invite use cases.
package invitecommand

import "errors"

var (
	ErrTokenRequired    = errors.New("token is required")
	ErrInviteIDRequired = errors.New("invitation id is required")
)
