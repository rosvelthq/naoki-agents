package gitpersist

import (
	"context"
	"fmt"
	"strings"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
)

// Head reads the commit and branch /workspace is at, in one exec. A detached
// HEAD reports an empty branch. The sha is checked to be a full 40-hex commit,
// so a caller can store it as a restore point as-is.
func Head(ctx context.Context, env unit.Executor) (sha, branch string, err error) {
	if env == nil {
		return "", "", fmt.Errorf("gitpersist: environment is nil")
	}
	ws := agentlooptools.WorkspacePath
	// rev-parse applies --abbrev-ref only to the arguments after it: the first
	// line is the full sha, the second the short branch name.
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "HEAD", "--abbrev-ref", "HEAD"}, ws)
	if err != nil {
		return "", "", err
	}
	if res.ExitCode != 0 {
		return "", "", fmt.Errorf("rev-parse: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	lines := strings.Fields(res.Stdout)
	if len(lines) == 0 || !IsCommitSHA(lines[0]) {
		return "", "", fmt.Errorf("rev-parse: unexpected output %q", strings.TrimSpace(res.Stdout))
	}
	sha = lines[0]
	if len(lines) > 1 && lines[1] != "HEAD" {
		branch = lines[1]
	}
	return sha, branch, nil
}

// IsCommitSHA reports whether s is a full lowercase SHA-1 commit id.
func IsCommitSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
