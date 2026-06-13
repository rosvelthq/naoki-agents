package library

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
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

// EnsureVCSToolInstalled checks whether git is present inside the environment
// and installs it via the OS package manager when missing.
func EnsureVCSToolInstalled(ctx context.Context, env output.Environment) error {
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

// EvalScript is the inventory command run inside each repo environment.
const EvalScript = `set -eu
echo "### tree"
find /workspace -maxdepth 3 -type f -not -path '*/.git/*' | head -n 200
echo
echo "### manifests"
for f in README.md README package.json go.mod Cargo.toml pyproject.toml requirements.txt pom.xml build.gradle Gemfile; do
  if [ -f "/workspace/$f" ]; then
    echo "--- $f"
    head -c 4096 "/workspace/$f" || true
    echo
  fi
done
`
