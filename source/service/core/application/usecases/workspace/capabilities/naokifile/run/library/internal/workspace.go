package internal

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/services/agentruntime/tools/unit"
)

// SplitRepoFullName parses "owner/name" from a VCS full_name.
func SplitRepoFullName(full string) (owner, name string, err error) {
	i := strings.IndexByte(full, '/')
	if i <= 0 || i == len(full)-1 {
		return "", "", fmt.Errorf("invalid repo full_name %q", full)
	}
	return full[:i], full[i+1:], nil
}

// EnsureGit installs git in the workspace environment when missing.
func EnsureGit(ctx context.Context, env unit.Executor) error {
	const script = `set -e
if command -v git >/dev/null 2>&1; then exit 0; fi
if command -v apk >/dev/null 2>&1; then apk add --no-cache git
elif command -v apt-get >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get update -qq && apt-get install -y -qq --no-install-recommends git && rm -rf /var/lib/apt/lists/*
elif command -v dnf >/dev/null 2>&1; then dnf install -y -q git
elif command -v yum >/dev/null 2>&1; then yum install -y -q git
elif command -v zypper >/dev/null 2>&1; then zypper -n install git
elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm git
else echo "naoki: no supported package manager" >&2; exit 1
fi`
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		res, err := env.Exec(ctx, []string{"/bin/sh", "-c", script}, "/")
		if err != nil {
			lastErr = fmt.Errorf("ensure git: %w", err)
		} else if res.ExitCode != 0 {
			lastErr = fmt.Errorf("ensure git exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
		} else {
			return nil
		}
	}
	return lastErr
}
