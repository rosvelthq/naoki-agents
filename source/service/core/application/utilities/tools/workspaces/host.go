package workspaces

import (
	"sort"
	"strings"

	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

// Binding maps a short workspace name to its running container.
type Binding struct {
	Name        string
	ContainerID string
}

// Host routes workspace-bound tools to containers.
type Host struct {
	runtime    output.ContainerRuntime
	workspaces map[string]string
	names      []string
}

// New constructs a host over N workspace bindings.
func New(runtime output.ContainerRuntime, bindings []Binding) *Host {
	h := &Host{
		runtime:    runtime,
		workspaces: make(map[string]string, len(bindings)),
		names:      make([]string, 0, len(bindings)),
	}
	for _, b := range bindings {
		if _, dup := h.workspaces[b.Name]; dup {
			panic("workspaces: duplicate binding: " + b.Name)
		}
		h.workspaces[b.Name] = b.ContainerID
		h.names = append(h.names, b.Name)
	}
	sort.Strings(h.names)
	return h
}

func (h *Host) Runtime() output.ContainerRuntime { return h.runtime }

func (h *Host) ResolveWorkspace(name string) (string, bool) {
	id, ok := h.workspaces[name]
	return id, ok
}

func (h *Host) WorkspaceNames() []string {
	out := make([]string, len(h.names))
	copy(out, h.names)
	return out
}

// Names is an alias for WorkspaceNames.
func (h *Host) Names() []string { return h.WorkspaceNames() }

// Resolve is an alias for ResolveWorkspace.
func (h *Host) Resolve(name string) (string, bool) { return h.ResolveWorkspace(name) }

var _ core.Host = (*Host)(nil)

// String describes bindings for error messages.
func (h *Host) String() string {
	return "workspaces[" + strings.Join(h.names, ", ") + "]"
}
