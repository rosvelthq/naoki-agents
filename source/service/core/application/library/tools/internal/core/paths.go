package core

import (
	"fmt"
	"path"
	"strings"

	wshelpers "naokiagents/service/core/application/usecases/workspace/library"
)

// WorkspacePath is the in-environment directory the agent operates in.
const WorkspacePath = wshelpers.PlatformWorkspaceMount

// ResolveWorkspacePath rejects paths that escape WorkspacePath.
func ResolveWorkspacePath(p string) (string, error) {
	if p == "" {
		return "", fmt.Errorf("path: empty")
	}
	// Accept Windows-style separators in tool arguments.
	p = strings.ReplaceAll(p, "\\", "/")
	cleaned := path.Clean(p)
	if !path.IsAbs(cleaned) {
		cleaned = path.Clean(path.Join(WorkspacePath, cleaned))
	}
	if cleaned != WorkspacePath && !strings.HasPrefix(cleaned, WorkspacePath+"/") {
		return "", fmt.Errorf("path: %q outside %s", p, WorkspacePath)
	}
	return cleaned, nil
}
