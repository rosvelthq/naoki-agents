package workspaces

import (
	"fmt"
	"sort"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output/pod"
)

// Host routes workspace-bound tools to environments in a group.
type Host struct {
	group pod.Ecosystem
}

// New constructs a host over an environments group. All Boot calls for the
// session must finish before New when tools need an accurate workspace list.
func New(group pod.Ecosystem) *Host {
	return &Host{group: group}
}

func (h *Host) Group() pod.Ecosystem { return h.group }

func (h *Host) ResolveWorkspace(name string) (pod.Pod, bool) {
	env, err := h.group.Get(name)
	if err != nil {
		return nil, false
	}
	return env, true
}

// WorkspaceTools returns pod.Tools when the resolved workspace exposes them.
// This is the single Host-side bridge; call sites must not type-assert Pod.
func (h *Host) WorkspaceTools(name string) pod.Tools {
	env, ok := h.ResolveWorkspace(name)
	if !ok {
		return nil
	}
	return pod.ToolsOf(env)
}

func (h *Host) WorkspaceNames() []string {
	envs := h.group.Pods()
	names := make([]string, 0, len(envs))
	for k := range envs {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Names is an alias for WorkspaceNames.
func (h *Host) Names() []string { return h.WorkspaceNames() }

// Resolve is an alias for ResolveWorkspace.
func (h *Host) Resolve(name string) (pod.Pod, bool) {
	return h.ResolveWorkspace(name)
}

var _ core.Host = (*Host)(nil)

// String describes bindings for error messages.
func (h *Host) String() string {
	return "workspaces[" + strings.Join(h.WorkspaceNames(), ", ") + "]"
}

// ErrWorkspaceNotFound is returned when Get fails for a workspace key.
var ErrWorkspaceNotFound = fmt.Errorf("workspace not found in environments group")
