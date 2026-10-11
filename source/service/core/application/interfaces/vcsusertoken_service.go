package interfaces

import (
	"context"
	"errors"
)

// ErrVCSUserNotConnected means the account has no usable provider identity:
// never connected, or its tokens can no longer be renewed. Only reconnecting
// the account fixes it.
var ErrVCSUserNotConnected = errors.New("user has no linked GitHub identity")

// VCSUserTokenService hands out a live provider access token for a Naoki
// account, renewing it with the stored refresh token when it has expired.
type VCSUserTokenService interface {
	AccessToken(ctx context.Context, accountID string) (string, error)
}
