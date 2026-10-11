package gitensure

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"naokiagents/services/agentruntime/tools/unit"
)

var escalateBasenames = map[string]struct{}{
	"package-lock.json":   {},
	"yarn.lock":           {},
	"pnpm-lock.yaml":      {},
	"npm-shrinkwrap.json": {},
	"Cargo.lock":          {},
	"go.sum":              {},
	"poetry.lock":         {},
	"Pipfile.lock":        {},
	"Gemfile.lock":        {},
	"composer.lock":       {},
	"Podfile.lock":        {},
	"flake.lock":          {},
}

var escalateExt = map[string]struct{}{
	".png": {}, ".jpg": {}, ".jpeg": {}, ".gif": {}, ".webp": {}, ".ico": {},
	".pdf": {}, ".zip": {}, ".gz": {}, ".tgz": {}, ".bz2": {}, ".xz": {},
	".so": {}, ".dylib": {}, ".dll": {}, ".exe": {}, ".wasm": {},
	".woff": {}, ".woff2": {}, ".ttf": {}, ".otf": {}, ".eot": {},
	".mp3": {}, ".mp4": {}, ".mov": {}, ".webm": {},
}

// EscalatePaths returns conflict paths that must not be auto-resolved
// (lockfiles / binaries). Empty means all paths are eligible for Phase C.
func EscalatePaths(paths []string) []string {
	var out []string
	for _, p := range paths {
		if ShouldEscalate(p) {
			out = append(out, p)
		}
	}
	return out
}

// ShouldEscalate reports whether path is deny-listed for agent resolve.
func ShouldEscalate(path string) bool {
	base := filepath.Base(strings.TrimSpace(path))
	if base == "" {
		return false
	}
	if _, ok := escalateBasenames[base]; ok {
		return true
	}
	ext := strings.ToLower(filepath.Ext(base))
	_, ok := escalateExt[ext]
	return ok
}

// AbortMerge runs git merge --abort (best-effort).
func AbortMerge(ctx context.Context, env unit.Executor, workspaceDir string) {
	if env == nil {
		return
	}
	ws := strings.TrimSpace(workspaceDir)
	if ws == "" {
		ws = defaultWorkspace
	}
	_, _ = env.Exec(ctx, []string{"git", "-C", ws, "merge", "--abort"}, ws)
}

// MergeInProgress is true when MERGE_HEAD exists.
func MergeInProgress(ctx context.Context, env unit.Executor, workspaceDir string) bool {
	if env == nil {
		return false
	}
	ws := strings.TrimSpace(workspaceDir)
	if ws == "" {
		ws = defaultWorkspace
	}
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "-q", "--verify", "MERGE_HEAD"}, ws)
	return err == nil && res.ExitCode == 0
}

// RemainingConflicts lists unmerged paths (empty when clean).
func RemainingConflicts(ctx context.Context, env unit.Executor, workspaceDir string) []string {
	ws := strings.TrimSpace(workspaceDir)
	if ws == "" {
		ws = defaultWorkspace
	}
	return conflictPaths(ctx, env, ws)
}

// PushBranch pushes HEAD to origin/<branch> without --force (W3809 D7).
func PushBranch(ctx context.Context, env unit.Executor, workspaceDir, pushBranch string, refreshRemoteURL func(context.Context) (string, error)) (headSHA string, err error) {
	if env == nil {
		return "", fmt.Errorf("gitensure: environment is nil")
	}
	ws := strings.TrimSpace(workspaceDir)
	if ws == "" {
		ws = defaultWorkspace
	}
	pushBranch = strings.TrimSpace(pushBranch)
	if pushBranch == "" {
		br, berr := revParseAbbrev(ctx, env, ws)
		if berr != nil {
			return "", berr
		}
		pushBranch = br
	}
	if isProtectedBranch(pushBranch) {
		return "", fmt.Errorf("gitensure: refusing to push protected branch %q", pushBranch)
	}
	head, err := revParse(ctx, env, ws, "HEAD")
	if err != nil {
		return "", err
	}
	if refreshRemoteURL != nil {
		url, uerr := refreshRemoteURL(ctx)
		if uerr != nil {
			return head, &Error{Code: CodePushFailed, Message: "refresh remote: " + uerr.Error()}
		}
		if strings.TrimSpace(url) != "" {
			if err := setRemoteURL(ctx, env, ws, url); err != nil {
				return head, err
			}
		}
	}
	pushRes, err := env.Exec(ctx, []string{"git", "-C", ws, "push", "--set-upstream", "origin", "HEAD:" + pushBranch}, ws)
	if err != nil {
		return head, err
	}
	if pushRes.ExitCode != 0 {
		errText := strings.TrimSpace(pushRes.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(pushRes.Stdout)
		}
		return head, &Error{
			Code:    CodePushFailed,
			Message: fmt.Sprintf("git push: exit %d: %s", pushRes.ExitCode, errText),
		}
	}
	return head, nil
}
