package invite

import "time"

// IsPending reports whether the token is unused and not yet expired at the given instant.
// Matches SQL filters: used = false AND expires_at > at.
func (t InviteToken) IsPending(at time.Time) bool {
	return !t.Used && t.ExpiresAt.After(at)
}
