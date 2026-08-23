package gitpersist

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

// SetOriginURL replaces origin with cloneURL (typically a fresh InstallationCloneURL).
// Installation tokens expire in ~1h; baking one into remote.origin.url at boot
// causes silent push failures on long sessions unless refreshed before push.
func SetOriginURL(ctx context.Context, env output.Environment, ws, cloneURL string) error {
	if env == nil {
		return fmt.Errorf("gitpersist: environment is nil")
	}
	url := strings.TrimSpace(cloneURL)
	if url == "" {
		return fmt.Errorf("gitpersist: clone URL is empty")
	}
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "remote", "set-url", "origin", url}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		errText := strings.TrimSpace(res.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(res.Stdout)
		}
		return fmt.Errorf("git remote set-url: exit %d: %s", res.ExitCode, errText)
	}
	return nil
}

// refreshOrigin runs Options.RefreshRemoteURL when set, then updates origin.
func refreshOrigin(ctx context.Context, env output.Environment, ws string, opt Options) error {
	if opt.RefreshRemoteURL == nil {
		return nil
	}
	url, err := opt.RefreshRemoteURL(ctx)
	if err != nil {
		return fmt.Errorf("refresh remote URL: %w", err)
	}
	return SetOriginURL(ctx, env, ws, url)
}
