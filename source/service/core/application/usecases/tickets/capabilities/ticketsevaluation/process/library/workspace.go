package library

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	fslistdir "naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	"naokiagents/service/core/application/unit"
)

// RepoInventory pairs a resolved repo with inventory text for the agent prompt.
type RepoInventory struct {
	Repo      ResolvedRepo
	Inventory string
}

// SanitizeRepoKey turns "owner/name" into a filesystem-safe workspace key.
func SanitizeRepoKey(k string) string {
	return strings.ReplaceAll(k, "/", "__")
}

// OriginRemote returns git remote.origin.url from common workspace roots.
func OriginRemote(ctx context.Context, env unit.Executor) (string, bool) {
	if env == nil {
		return "", false
	}
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", originRemoteScript}, "/")
	if err != nil || res.ExitCode != 0 {
		return "", false
	}
	remote := strings.TrimSpace(res.Stdout)
	if remote == "" {
		return "", false
	}
	return remote, true
}

// RepoKeyFromRemote normalizes a git remote URL to "owner/name".
func RepoKeyFromRemote(remote string) string {
	u := strings.TrimSpace(remote)
	u = strings.TrimSuffix(u, ".git")
	u = strings.TrimSuffix(u, "/")
	switch {
	case strings.HasPrefix(u, "git@"):
		if i := strings.Index(u, ":"); i >= 0 {
			u = u[i+1:]
		}
	case strings.Contains(u, "://"):
		if i := strings.Index(u, "://"); i >= 0 {
			u = u[i+3:]
		}
		if i := strings.Index(u, "/"); i >= 0 {
			u = u[i+1:]
		}
	}
	return strings.Trim(u, "/")
}

const originRemoteScript = `set -eu
for d in /workspace/repo /workspace; do
  if git -C "$d" rev-parse --git-dir >/dev/null 2>&1; then
    git -C "$d" remote get-url origin
    exit 0
  fi
done
exit 1
`

// EnsureVCSToolInstalled checks whether git is present inside the environment
// and installs it via the OS package manager when missing.
func EnsureVCSToolInstalled(ctx context.Context, env unit.Executor) error {
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", VCSInstallScript}, "/")
	if err != nil {
		return fmt.Errorf("ensure vcs tool: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("ensure vcs tool exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// VCSInstallScript checks for git and installs it when missing.
const VCSInstallScript = `set -e
if command -v git >/dev/null 2>&1; then exit 0; fi
if command -v apk >/dev/null 2>&1; then apk add --no-cache git
elif command -v apt-get >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get update -qq && apt-get install -y -qq --no-install-recommends git && rm -rf /var/lib/apt/lists/*
elif command -v dnf >/dev/null 2>&1; then dnf install -y -q git
elif command -v yum >/dev/null 2>&1; then yum install -y -q git
elif command -v zypper >/dev/null 2>&1; then zypper -n install git
elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm git
else echo "naoki: no supported package manager (apk/apt-get/dnf/yum/zypper/pacman)" >&2; exit 1
fi`

// SeedRootListDir runs list_dir at the workspace root (limit 25, full TOON fields).
func SeedRootListDir(ctx context.Context, env unit.Executor) (string, error) {
	if env == nil {
		return "", fmt.Errorf("seed list_dir: nil pod")
	}
	raw, err := json.Marshal(map[string]any{
		"path":           ".",
		"limit":          25,
		"child_limit":    5,
		"fields":         []string{"path", "kind", "child_count"},
		"omitted_fields": []string{"path", "reason"},
	})
	if err != nil {
		return "", fmt.Errorf("seed list_dir args: %w", err)
	}
	res, err := fslistdir.Run(ctx, env, raw)
	if err != nil {
		return "", fmt.Errorf("seed list_dir: %w", err)
	}
	out := strings.TrimSpace(res.Content)
	if out == "" {
		return "", fmt.Errorf("seed list_dir: empty result")
	}
	// Feedback paths return a human message without TOON headers.
	if !strings.HasPrefix(out, "listed[") {
		return "", fmt.Errorf("seed list_dir: %s", out)
	}
	return out, nil
}
