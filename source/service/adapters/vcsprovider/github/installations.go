package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	gh "github.com/google/go-github/v68/github"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

var _ output.VCSAppClient = (*Registry)(nil)

// GetInstallation fetches the installation identified by externalID using the
// App's JWT (not an installation token). The returned record has an empty ID;
// callers persist it via VCSInstallationRepository.Upsert.
func (r *Registry) GetInstallation(ctx context.Context, externalID string) (*vcs.Installation, error) {
	id, err := strconv.ParseInt(externalID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid GitHub installation ID %q: %w", externalID, err)
	}

	jwtToken, err := generateJWT(r.cfg.AppID, r.key)
	if err != nil {
		return nil, err
	}
	appClient := gh.NewClient(&http.Client{Transport: &jwtTransport{token: jwtToken}})

	inst, _, err := appClient.Apps.GetInstallation(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get GitHub installation %d: %w", id, err)
	}
	if inst == nil || inst.Account == nil {
		return nil, errors.New("github installation response missing account")
	}

	return &vcs.Installation{
		Provider:        vcs.ProviderGitHub,
		InstallationRID: externalID,
		AccountRID:      inst.Account.GetID(),
		AccountLogin:    inst.Account.GetLogin(),
		AccountType:     parseAccountType(inst.Account.GetType()),
		Status:          installationStatus(inst.GetSuspendedAt()),
	}, nil
}

func parseAccountType(s string) vcs.AccountType {
	switch s {
	case "Organization":
		return vcs.AccountTypeOrganization
	default:
		return vcs.AccountTypeUser
	}
}

func installationStatus(suspendedAt gh.Timestamp) vcs.InstallationStatus {
	if !suspendedAt.IsZero() {
		return vcs.InstallationStatusSuspended
	}
	return vcs.InstallationStatusActive
}
