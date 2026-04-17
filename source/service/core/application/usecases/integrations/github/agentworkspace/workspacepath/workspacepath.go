// Package workspacepath holds the resolution and validation rules that all
// agent-workspace use cases share. Keeping them in one place ensures every
// verb (prepare/commit/push/cleanup) enforces the same containment policy.
package workspacepath

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrInvalidPath is returned when a caller-supplied workspace path is not
// a subdirectory of the configured workspace root.
var ErrInvalidPath = errors.New("workspace path is not under the configured root")

// Resolve turns (root, taskID) into an absolute path under root. Refuses
// empty inputs and any taskID containing path separators — the task ID is
// used as the directory name and must not escape the root.
func Resolve(root, taskID string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("workspace root is not configured")
	}
	if taskID == "" {
		return "", fmt.Errorf("task id is required")
	}
	if strings.ContainsAny(taskID, `/\`) || taskID == "." || taskID == ".." {
		return "", fmt.Errorf("invalid task id %q", taskID)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	return filepath.Join(absRoot, taskID), nil
}

// ValidateUnderRoot confirms that path is a subdirectory of root. Returns
// ErrInvalidPath if not — callers pattern-match on this sentinel rather than
// parsing the error string.
func ValidateUnderRoot(root, path string) error {
	if root == "" {
		return fmt.Errorf("workspace root is not configured")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve workspace root: %w", err)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve workspace path: %w", err)
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ErrInvalidPath
	}
	return nil
}
