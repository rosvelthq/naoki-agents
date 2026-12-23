package output

import (
	"context"
	"errors"
	"time"

	"naokiagents/service/core/domain/vcs"
)

// VCSUserOAuthClient is the port for calls made with a *user* OAuth token
// (plan 07). These are distinct from VCSAppClient (App JWT) and from the
// installation-scoped VCSProvider: the user token is what proves the caller
// can see a given repo under a given installation, which is the only thing
// that authorises a repo→project link for an organization.
//
// The client never stores or mutates state; it is a stateless wrapper around
// the provider's HTTP API. Caching belongs to callers.
type VCSUserOAuthClient interface {
	// AuthorizeURL returns the provider URL the user must visit to grant
	// consent. state is the signed token from OAuthStateSigner. The returned
	// URL must embed client_id, redirect_uri, scope, and state.
	AuthorizeURL(state string) string

	// ExchangeCode converts the auth-code received on the callback into an
	// access token plus identity metadata (provider user id + login). The
	// returned token is sensitive — callers must persist it through the user
	// identity repository, never log or return it.
	ExchangeCode(ctx context.Context, code string) (*OAuthTokenResult, error)

	// RefreshToken trades a refresh token for a new access token (and a new
	// refresh token: they are single use). Identity fields stay empty.
	RefreshToken(ctx context.Context, refreshToken string) (*OAuthTokenResult, error)

	// ListUserInstallations fetches the installations visible to the user
	// whose token this call uses. Used to surface "which installations can
	// I see" in the UI.
	ListUserInstallations(ctx context.Context, accessToken string) ([]vcs.Installation, error)

	// ListInstallationRepositories fetches the repositories the user can see
	// under the given installation. externalInstallationID is the provider-
	// native installation id (string form of the numeric GitHub id).
	ListInstallationRepositories(ctx context.Context, accessToken string, externalInstallationID string) ([]vcs.InstallationRepo, error)

	// ListBranches returns the branch names for owner/repo as seen by the
	// user's OAuth token. owner and repo are the provider-native components
	// of the repository's full_name (e.g. "acme" and "backend").
	ListBranches(ctx context.Context, accessToken, owner, repo string) ([]string, error)
}

// OAuthTokenResult is the outcome of ExchangeCode. ProviderUserID and Login
// come from a follow-up GET /user call made with the fresh access token so
// the server never trusts client-supplied identity fields.
// ErrVCSUserTokenRejected marks a user token (access or refresh) the provider
// no longer accepts: expired, revoked, or already used. Only reconnecting the
// account fixes it.
var ErrVCSUserTokenRejected = errors.New("vcs user token rejected by provider")

type OAuthTokenResult struct {
	AccessToken           string
	Scopes                []string
	TokenExpiresAt        *time.Time
	RefreshToken          string
	RefreshTokenExpiresAt *time.Time
	ProviderUserID        int64
	Login                 string
}
