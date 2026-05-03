package bootstrap

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command starts a workspace bootstrap container.
//
// When HostWorkspaceHostPath is non-empty, the given host directory is
// bind-mounted into the container at WorkspaceContainerMount. When it is
// empty, the runtime provisions ephemeral container-managed storage instead
// (no host filesystem involvement), which is the preferred default for
// evaluation, execution, and smoke pipelines.
type Command struct {
	interfaces.UseCaseBaseCommand

	Image                   string
	HostWorkspaceHostPath   string // optional; empty → ephemeral workspace
	WorkspaceContainerMount string // empty defaults to helpers.PlatformWorkspaceMount (/workspace)

	ReadOnly bool

	Env            map[string]string
	ResourceLimits output.ResourceLimits
	NetworkMode    output.NetworkMode

	JobID  string
	Labels map[string]string

	StopTimeout time.Duration
}

// Response carries a running [Session]; callers must defer [Session.Close].
type Response struct {
	interfaces.UseCaseBaseResult
	Session *Session
}
