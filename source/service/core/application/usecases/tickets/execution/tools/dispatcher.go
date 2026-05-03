package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	wshelpers "naokiagents/service/core/application/usecases/workspace/helpers"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// WorkspacePath is the in-container directory the agent operates in
// inside *each* workspace container. Every workspace-bound tool refuses
// paths that don't sit beneath this prefix. Single source of truth:
// [wshelpers.PlatformWorkspaceMount].
const WorkspacePath = wshelpers.PlatformWorkspaceMount

// MaxResultBytes caps every tool result before it goes back to the
// model, matching the per-call budget called out in the spec.
const MaxResultBytes = 64 * 1024

// TruncationSentinel is appended to any result trimmed to MaxResultBytes.
const TruncationSentinel = "\n... (truncated)"

// Result is the dispatcher's answer for one tool call.
type Result struct {
	Content string
	Abort   bool
	Stop    ticketexecution.StoppedReason
}

// WorkspaceBinding maps a short repo name (the token the agent uses in
// the `workspace` argument on every workspace-bound tool) to its
// running container.
type WorkspaceBinding struct {
	Name        string
	ContainerID string
}

// Dispatcher routes tool calls to implementations across one or more
// workspaces. Every workspace-bound tool requires a `workspace` argument
// naming one of the bindings; virtual tools (done, give_up) ignore it.
type Dispatcher struct {
	runtime    output.ContainerRuntime
	workspaces map[string]string
	names      []string
}

// NewDispatcher constructs a dispatcher over N workspace bindings.
// Single-workspace attempts pass exactly one binding.
func NewDispatcher(runtime output.ContainerRuntime, bindings []WorkspaceBinding) *Dispatcher {
	d := &Dispatcher{
		runtime:    runtime,
		workspaces: make(map[string]string, len(bindings)),
		names:      make([]string, 0, len(bindings)),
	}
	for _, b := range bindings {
		if _, dup := d.workspaces[b.Name]; dup {
			panic("tools: duplicate workspace binding: " + b.Name)
		}
		d.workspaces[b.Name] = b.ContainerID
		d.names = append(d.names, b.Name)
	}
	sort.Strings(d.names)
	return d
}

// Names returns the workspace names in deterministic order — used by
// the prompt builder and by error messages.
func (d *Dispatcher) Names() []string {
	out := make([]string, len(d.names))
	copy(out, d.names)
	return out
}

// Resolve returns the container ID bound to name, or ("", false) if no
// such workspace was registered.
func (d *Dispatcher) Resolve(name string) (string, bool) {
	id, ok := d.workspaces[name]
	return id, ok
}

// Dispatch executes one [output.LLMToolCall] and returns the Result the
// loop should feed back to the model.
//
// Categorised failure handling:
//
//   - Unknown tool name → structured feedback, not a Go error.
//   - JSON-decode error on args → structured feedback.
//   - Missing / unknown `workspace` on a workspace-bound tool →
//     structured feedback listing the available workspaces.
//   - Runtime error (container died, exec failed) → return Go error;
//     the loop maps this to a stop with [ticketexecution.StoppedReasonToolError].
func (d *Dispatcher) Dispatch(ctx context.Context, call output.LLMToolCall) (Result, error) {
	entry, ok := registry[call.Name]
	if !ok {
		return Result{Content: fmt.Sprintf("unknown tool: %s", call.Name)}, nil
	}
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}

	containerID := ""
	if entry.workspaceBound {
		var env workspaceEnvelope
		if err := json.Unmarshal(args, &env); err != nil {
			return Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
		}
		if env.Workspace == "" {
			return Result{Content: fmt.Sprintf("%s: missing required `workspace` argument; available: %s",
				call.Name, strings.Join(d.names, ", "))}, nil
		}
		id, ok := d.workspaces[env.Workspace]
		if !ok {
			return Result{Content: fmt.Sprintf("%s: unknown workspace %q; available: %s",
				call.Name, env.Workspace, strings.Join(d.names, ", "))}, nil
		}
		containerID = id
	}

	res, err := entry.fn(ctx, d.runtime, containerID, args)
	if err != nil {
		return Result{}, err
	}
	res.Content = truncate(res.Content)
	return res, nil
}

// workspaceEnvelope is the minimal shape the dispatcher peeks at to
// route a workspace-bound call. The full args are passed through to the
// tool impl; this only extracts the routing key.
type workspaceEnvelope struct {
	Workspace string `json:"workspace"`
}

// toolFunc is the signature every tool implementation in this package
// shares. For workspace-bound tools, containerID is pre-resolved by the
// dispatcher; virtual tools receive an empty string.
type toolFunc func(ctx context.Context, rt output.ContainerRuntime, containerID string, args json.RawMessage) (Result, error)

type toolEntry struct {
	fn             toolFunc
	workspaceBound bool
}

var registry = map[string]toolEntry{}

func register(name string, fn toolFunc) {
	if _, dup := registry[name]; dup {
		panic("tools: duplicate registration: " + name)
	}
	registry[name] = toolEntry{fn: fn, workspaceBound: true}
}

// registerVirtual is for tools that do not act on a workspace (done,
// give_up). The dispatcher does not require a `workspace` argument.
func registerVirtual(name string, fn toolFunc) {
	if _, dup := registry[name]; dup {
		panic("tools: duplicate registration: " + name)
	}
	registry[name] = toolEntry{fn: fn, workspaceBound: false}
}

func truncate(s string) string {
	if len(s) <= MaxResultBytes {
		return s
	}
	return s[:MaxResultBytes-len(TruncationSentinel)] + TruncationSentinel
}

// decodeArgs unmarshals the raw arguments into v. The error string is
// shaped for direct return as feedback to the model.
func decodeArgs(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

// feedback wraps a non-Go-error tool failure (bad arguments, refused
// path, etc.) as a Result that the model can read and react to.
func feedback(format string, args ...any) (Result, error) {
	return Result{Content: fmt.Sprintf(format, args...)}, nil
}
