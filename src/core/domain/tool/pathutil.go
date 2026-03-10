package tool

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ValidatePath ensures relPath resolves to a location within workspaceRoot.
// It rejects absolute paths and symlink-based escapes.
func ValidatePath(workspaceRoot, relPath string) (string, error) {
	if filepath.IsAbs(relPath) {
		return "", fmt.Errorf("absolute paths not allowed: %s", relPath)
	}

	joined := filepath.Join(workspaceRoot, relPath)
	cleaned := filepath.Clean(joined)

	// Resolve the parent directory through symlinks to catch escapes.
	dir := filepath.Dir(cleaned)
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		if os.IsNotExist(err) {
			// Parent doesn't exist yet (e.g., write_file with new dirs).
			// Walk up to the first existing ancestor and verify it.
			return validateAncestor(workspaceRoot, cleaned)
		}
		return "", fmt.Errorf("resolving path: %w", err)
	}

	resolvedRoot, err := filepath.EvalSymlinks(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("resolving workspace root: %w", err)
	}

	resolved := filepath.Join(resolvedDir, filepath.Base(cleaned))
	if !strings.HasPrefix(resolved, resolvedRoot+string(filepath.Separator)) && resolved != resolvedRoot {
		return "", fmt.Errorf("path escapes workspace: %s", relPath)
	}

	return cleaned, nil
}

func validateAncestor(workspaceRoot, target string) (string, error) {
	resolvedRoot, err := filepath.EvalSymlinks(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("resolving workspace root: %w", err)
	}

	cur := target
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("path escapes workspace: no ancestor within root")
		}

		resolved, err := filepath.EvalSymlinks(parent)
		if err != nil {
			if os.IsNotExist(err) {
				cur = parent
				continue
			}
			return "", fmt.Errorf("resolving ancestor: %w", err)
		}

		if !strings.HasPrefix(resolved, resolvedRoot+string(filepath.Separator)) && resolved != resolvedRoot {
			return "", fmt.Errorf("path escapes workspace")
		}
		return target, nil
	}
}
