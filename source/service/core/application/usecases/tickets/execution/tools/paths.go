package tools

import (
	"fmt"
	"path"
	"strings"
)

// resolveWorkspacePath rejects paths that escape WorkspacePath. The
// returned path is always cleaned and absolute. Empty input is
// rejected so the caller cannot accidentally widen the scope to the
// workspace root.
func resolveWorkspacePath(p string) (string, error) {
	if p == "" {
		return "", fmt.Errorf("path: empty")
	}
	cleaned := path.Clean(p)
	if !path.IsAbs(cleaned) {
		cleaned = path.Clean(path.Join(WorkspacePath, cleaned))
	}
	if cleaned != WorkspacePath && !strings.HasPrefix(cleaned, WorkspacePath+"/") {
		return "", fmt.Errorf("path: %q outside %s", p, WorkspacePath)
	}
	return cleaned, nil
}
