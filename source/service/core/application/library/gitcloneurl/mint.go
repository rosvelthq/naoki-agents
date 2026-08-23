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
	instID := strings.TrimSpace(repo.InstallationID)
	if instID == "" {
		return "", fmt.Errorf("gitcloneurl: repository %s has no installation", repositoryID)
	}
	provider, err := vcs.ForInstallation(ctx, instID)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: vcs provider: %w", err)
	}
	url, err := provider.InstallationCloneURL(ctx, owner, name)
	if err != nil {
		return "", fmt.Errorf("gitcloneurl: mint clone URL: %w", err)
	}
	return url, nil
}
