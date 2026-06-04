package invite

import (
	"testing"
	"time"
)

func TestInviteToken_IsPending(t *testing.T) {
	now := time.Date(2026, 6, 4, 12, 0, 0, 0, time.UTC)
	tok := InviteToken{
		Used:      false,
		ExpiresAt: now.Add(time.Hour),
	}

	if !tok.IsPending(now) {
		t.Fatal("expected pending before expiry")
	}
	if tok.IsPending(now.Add(2 * time.Hour)) {
		t.Fatal("expected not pending after expiry")
	}
	if tok.IsPending(now.Add(time.Hour)) {
		t.Fatal("expected not pending when expires_at equals at (SQL expires_at > now)")
	}

	tok.Used = true
	if tok.IsPending(now) {
		t.Fatal("expected not pending when used")
	}
}
