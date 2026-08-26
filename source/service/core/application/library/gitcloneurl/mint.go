// Package gitcloneurl mints short-lived HTTPS clone URLs for environment git remotes.
package gitcloneurl

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/ports/output"
)

// ForRepository returns a fresh InstallationCloneURL for the given repository row id.
func ForRepository(
	ctx context.Context,
	repos output.VCSRepositoryRepository,
	vcs output.VCSProviderRegistry,
	repositoryID string,
) (string, error) {
	repositoryID = strings.TrimSpace(repositoryID)
	if repositoryID == "" {
		return "", fmt.Errorf("gitcloneurl: repository id is required")
	}
	if repos == nil || vcs == nil {
		return "", fmt.Errorf("gitcloneurl: repos and vcs registry are required")
	}
	repo, err := repos.GetByID(ctx, repositoryID)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: get repository: %w", err)
	}
	if repo == nil {
		return "", fmt.Errorf("gitcloneurl: repository %s not found", repositoryID)
	}
	owner, name, err := execbranch.SplitFullName(repo.FullName)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: split full name: %w", err)
	}
	instRID := strings.TrimSpace(repo.InstallationRID)
	if instRID == "" {
		return "", fmt.Errorf("gitcloneurl: repository %s has no installation rid", repositoryID)
	}
	provider, err := vcs.ForInstallation(ctx, instRID)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: vcs provider: %w", err)
	}
	url, err := provider.InstallationCloneURL(ctx, owner, name)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: mint clone URL: %w", err)
	}
	return url, nil
}

// ForOwnerRepo mints a fresh InstallationCloneURL for owner/repo using the
// provider-native installation id (GitHub numeric installation RID).
func ForOwnerRepo(
	ctx context.Context,
	vcs output.VCSProviderRegistry,
	installationRID, owner, repo string,
) (string, error) {
	installationRID = strings.TrimSpace(installationRID)
	owner = strings.TrimSpace(owner)
	repo = strings.TrimSpace(repo)
	if installationRID == "" {
		return "", fmt.Errorf("gitcloneurl: installation rid is required")
	}
	if owner == "" || repo == "" {
		return "", fmt.Errorf("gitcloneurl: owner and repo are required")
	}
	if vcs == nil {
		return "", fmt.Errorf("gitcloneurl: vcs registry is required")
	}
	provider, err := vcs.ForInstallation(ctx, installationRID)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: vcs provider: %w", err)
	}
	url, err := provider.InstallationCloneURL(ctx, owner, repo)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: mint clone URL: %w", err)
	}
	return url, nil
}
