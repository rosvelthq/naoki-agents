package vcsusertoken

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

var now = time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) *time.Time { t := now.Add(d); return &t }

// stored is the identities table: one row, rewritten by Upsert.
type stored struct {
	row     *vcs.UserIdentity
	upserts int
}

func (s *stored) repo() *testutil.MockVCSUserIdentityRepository {
	return &testutil.MockVCSUserIdentityRepository{
		GetByAccountFn: func(context.Context, string, vcs.ProviderKind) (*vcs.UserIdentity, error) {
			if s.row == nil {
				return nil, nil
			}
			cp := *s.row
			return &cp, nil
		},
		UpsertFn: func(_ context.Context, ident vcs.UserIdentity) (string, error) {
			s.upserts++
			s.row = &ident
			return "ident-1", nil
		},
	}
}

func newService(s *stored, refresh func(context.Context, string) (*output.OAuthTokenResult, error)) *Service {
	svc := NewService(s.repo(), &testutil.MockVCSUserOAuthClient{RefreshTokenFn: refresh})
	svc.now = func() time.Time { return now }
	return svc
}

func noRefresh(t *testing.T) func(context.Context, string) (*output.OAuthTokenResult, error) {
	return func(context.Context, string) (*output.OAuthTokenResult, error) {
		t.Fatal("refresh must not be called")
		return nil, nil
	}
}

func TestAccessToken_NotConnected(t *testing.T) {
	_, err := newService(&stored{}, noRefresh(t)).AccessToken(context.Background(), "acct")
	if !errors.Is(err, interfaces.ErrVCSUserNotConnected) {
		t.Fatalf("err = %v", err)
	}
}

func TestAccessToken_LiveTokenIsReturnedAsIs(t *testing.T) {
	for name, exp := range map[string]*time.Time{"no expiry": nil, "hours left": at(3 * time.Hour)} {
		s := &stored{row: &vcs.UserIdentity{AccessToken: "ghu_live", TokenExpiresAt: exp, RefreshToken: "ghr_1"}}
		got, err := newService(s, noRefresh(t)).AccessToken(context.Background(), "acct")
		if err != nil || got != "ghu_live" {
			t.Fatalf("%s: got %q, %v", name, got, err)
		}
	}
}

func TestAccessToken_ExpiredTokenIsRenewedAndStored(t *testing.T) {
	s := &stored{row: &vcs.UserIdentity{
		AccessToken: "ghu_old", TokenExpiresAt: at(time.Minute), // inside the renewal margin
		RefreshToken: "ghr_old", RefreshTokenExpiresAt: at(90 * 24 * time.Hour),
	}}
	svc := newService(s, func(_ context.Context, rt string) (*output.OAuthTokenResult, error) {
		if rt != "ghr_old" {
			t.Errorf("refreshed with %q", rt)
		}
		return &output.OAuthTokenResult{
			AccessToken: "ghu_new", TokenExpiresAt: at(8 * time.Hour),
			RefreshToken: "ghr_new", RefreshTokenExpiresAt: at(180 * 24 * time.Hour),
		}, nil
	})
	got, err := svc.AccessToken(context.Background(), "acct")
	if err != nil || got != "ghu_new" {
		t.Fatalf("got %q, %v", got, err)
	}
	if s.upserts != 1 || s.row.AccessToken != "ghu_new" || s.row.RefreshToken != "ghr_new" || !s.row.TokenExpiresAt.Equal(*at(8 * time.Hour)) {
		t.Fatalf("stored = %+v (upserts %d)", s.row, s.upserts)
	}
}

func TestAccessToken_ExpiredWithoutRefreshNeedsReconnect(t *testing.T) {
	cases := map[string]*vcs.UserIdentity{
		"connected before refresh tokens were kept": {AccessToken: "ghu_old", TokenExpiresAt: at(-time.Hour)},
		"refresh token expired too": {AccessToken: "ghu_old", TokenExpiresAt: at(-time.Hour),
			RefreshToken: "ghr_old", RefreshTokenExpiresAt: at(-time.Minute)},
	}
	for name, row := range cases {
		_, err := newService(&stored{row: row}, noRefresh(t)).AccessToken(context.Background(), "acct")
		if !errors.Is(err, interfaces.ErrVCSUserNotConnected) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
}

func TestAccessToken_RejectedRefreshNeedsReconnect(t *testing.T) {
	s := &stored{row: &vcs.UserIdentity{AccessToken: "ghu_old", TokenExpiresAt: at(-time.Hour), RefreshToken: "ghr_revoked"}}
	_, err := newService(s, func(context.Context, string) (*output.OAuthTokenResult, error) {
		return nil, fmt.Errorf("oauth token error: bad_refresh_token: %w", output.ErrVCSUserTokenRejected)
	}).AccessToken(context.Background(), "acct")
	if !errors.Is(err, interfaces.ErrVCSUserNotConnected) || s.upserts != 0 {
		t.Fatalf("err = %v, upserts %d", err, s.upserts)
	}
}

// Two requests read the same expired row; the first spends the single-use
// refresh token. The second's refresh is rejected, but the renewal is stored.
func TestAccessToken_LosingAConcurrentRefreshUsesTheWinnersToken(t *testing.T) {
	s := &stored{row: &vcs.UserIdentity{AccessToken: "ghu_old", TokenExpiresAt: at(-time.Hour), RefreshToken: "ghr_old"}}
	svc := newService(s, func(context.Context, string) (*output.OAuthTokenResult, error) {
		s.row = &vcs.UserIdentity{AccessToken: "ghu_winner", TokenExpiresAt: at(8 * time.Hour), RefreshToken: "ghr_winner"}
		return nil, output.ErrVCSUserTokenRejected
	})
	got, err := svc.AccessToken(context.Background(), "acct")
	if err != nil || got != "ghu_winner" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestAccessToken_ProviderOutageIsNotADisconnect(t *testing.T) {
	s := &stored{row: &vcs.UserIdentity{AccessToken: "ghu_old", TokenExpiresAt: at(-time.Hour), RefreshToken: "ghr_old"}}
	_, err := newService(s, func(context.Context, string) (*output.OAuthTokenResult, error) {
		return nil, errors.New("token exchange: github api: http 502")
	}).AccessToken(context.Background(), "acct")
	if err == nil || errors.Is(err, interfaces.ErrVCSUserNotConnected) {
		t.Fatalf("err = %v, want a plain upstream error", err)
	}
}
