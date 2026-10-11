package gitensure

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"naokiagents/services/agentruntime/tools/unit"
)

func ensureFetchBase(ctx context.Context, env unit.Executor, ws, base string) error {
	// Boot clones are often --depth=1 on the exec branch only; widen remotes then
	// materialize origin/<base> so HEAD..origin/<base> is countable.
	_, _ = env.Exec(ctx, []string{"git", "-C", ws, "remote", "set-branches", "origin", "*"}, ws)

	// Only pay for history expansion when the clone is actually shallow. Full
	// unshallow/deepen-max on every detect was a prod risk for large repos.
	if shallow, _ := isShallowRepo(ctx, env, ws); shallow {
		res, err := env.Exec(ctx, []string{"git", "-C", ws, "fetch", "--unshallow", "origin"}, ws)
		if err != nil {
			return err
		}
		if res.ExitCode != 0 {
			// Unshallow can fail (partial history, network); deepen enough for merge-base.
			deepen, derr := env.Exec(ctx, []string{"git", "-C", ws, "fetch", "--deepen", "1000", "origin"}, ws)
			if derr != nil {
				return derr
			}
			if deepen.ExitCode != 0 {
				errText := strings.TrimSpace(res.Stderr)
				if errText == "" {
					errText = strings.TrimSpace(deepen.Stderr)
				}
				return &Error{Code: CodeFetchFailed, Message: fmt.Sprintf("git unshallow/deepen: %s", errText)}
			}
		}
	}

	refspec := fmt.Sprintf("refs/heads/%s:refs/remotes/origin/%s", base, base)
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "fetch", "origin", refspec}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		errText := strings.TrimSpace(res.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(res.Stdout)
		}
		return &Error{Code: CodeFetchFailed, Message: fmt.Sprintf("git fetch origin %s: %s", base, errText)}
	}
	return nil
}

func isShallowRepo(ctx context.Context, env unit.Executor, ws string) (bool, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "--is-shallow-repository"}, ws)
	if err != nil {
		return false, err
	}
	if res.ExitCode != 0 {
		return false, nil
	}
	return strings.TrimSpace(res.Stdout) == "true", nil
}

func countDivergence(ctx context.Context, env unit.Executor, ws, base string) (behind, ahead int, headSHA string, err error) {
	mergeBaseRef := "origin/" + base
	script := fmt.Sprintf(`
set -e
cd %q
if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then echo REPO=false; exit 0; fi
echo REPO=true
echo HEAD=$(git rev-parse HEAD)
if ! git rev-parse --verify %s >/dev/null 2>&1; then echo ERR=missing_%s; exit 0; fi
BEHIND=$(git rev-list --count HEAD..%s) || { echo ERR=behind_count; exit 0; }
AHEAD=$(git rev-list --count %s..HEAD) || { echo ERR=ahead_count; exit 0; }
echo BEHIND=$BEHIND
echo AHEAD=$AHEAD
`, ws, mergeBaseRef, mergeBaseRef, mergeBaseRef, mergeBaseRef)
	res, err := env.Exec(ctx, []string{"sh", "-c", script}, ws)
	if err != nil {
		return 0, 0, "", err
	}
	if res.ExitCode != 0 {
		return 0, 0, "", &Error{Code: CodeFetchFailed, Message: strings.TrimSpace(res.Stderr)}
	}
	var repo bool
	var countErr string
	for _, line := range strings.Split(res.Stdout, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		switch key {
		case "REPO":
			repo = value == "true"
		case "HEAD":
			headSHA = value
		case "BEHIND":
			behind, _ = strconv.Atoi(value)
		case "AHEAD":
			ahead, _ = strconv.Atoi(value)
		case "ERR":
			countErr = value
		}
	}
	if !repo {
		return 0, 0, "", &Error{Code: CodeNotARepo, Message: "not a git repository"}
	}
	if countErr != "" {
		return 0, 0, headSHA, &Error{Code: CodeFetchFailed, Message: "git rev-list: " + countErr}
	}
	return behind, ahead, headSHA, nil
}

func conflictPaths(ctx context.Context, env unit.Executor, ws string) []string {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "diff", "--name-only", "--diff-filter=U"}, ws)
	if err != nil || res.ExitCode != 0 {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

func revParse(ctx context.Context, env unit.Executor, ws, rev string) (string, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", rev}, ws)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("rev-parse %s: exit %d: %s", rev, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout), nil
}

func revParseAbbrev(ctx context.Context, env unit.Executor, ws string) (string, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "--abbrev-ref", "HEAD"}, ws)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("rev-parse --abbrev-ref: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout), nil
}

func setRemoteURL(ctx context.Context, env unit.Executor, ws, url string) error {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "remote", "set-url", "origin", url}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return &Error{Code: CodePushFailed, Message: "git remote set-url: " + strings.TrimSpace(res.Stderr)}
	}
	return nil
}

func isProtectedBranch(branch string) bool {
	switch strings.ToLower(strings.TrimSpace(branch)) {
	case "main", "master":
		return true
	default:
		return false
	}
}
