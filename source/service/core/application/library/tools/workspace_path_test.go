package tools_test

import (
	"testing"

	legacy "naokiagents/service/core/application/usecases/workspace/library"
	runtimetools "naokiagents/services/agentruntime/tools"
)

func TestWorkspacePathMatchesRuntimeTools(t *testing.T) {
	if runtimetools.WorkspacePath != legacy.PlatformWorkspaceMount {
		t.Fatalf("runtime WorkspacePath = %q, legacy mount = %q", runtimetools.WorkspacePath, legacy.PlatformWorkspaceMount)
	}
}
