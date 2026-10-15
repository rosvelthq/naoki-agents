package workspaces

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/unit"
	"naokiagents/services/ecosystem"
)

// Provisioner is what a host needs of the Ecosystems service: run a command in a
// unit, run a tool in a unit, and say whether tools exist at all.
//
// Three methods, and none of them provisions or destroys anything. That is the
// point: the tools layer is handed a way to act inside units that already exist,
// not a way to create or tear them down. It used to be handed the whole live
// ecosystem.
type Provisioner interface {
	Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error)
	Declaration() ecosystem.Declaration
}

// Units resolves a workspace name to the unit it names, at call time.
//
// It is an interface and not a map because the two callers need different things
// and one of them needs freshness. A preview boot has every unit in hand the moment
// Provision returns, so Snapshot is enough. A session resolves against
// orc_environments and must re-read, so that tools work in the same turn a
// workspace was booted — a map captured at construction would have gone stale
// exactly when it mattered, and silently.
type Units interface {
	Unit(name string) (ecosystem.UnitRef, bool)
	Names() []string
}

// Host routes workspace-bound tools to units it resolves by name.
type Host struct {
	svc   Provisioner
	units Units
}

// New constructs a host over a resolver.
//
// It no longer takes a pod.Ecosystem. That meant the tools layer held something it
// could also have booted into, released, or disconnected — none of which a tool has
// any business doing.
func New(svc Provisioner, units Units) *Host {
	return &Host{svc: svc, units: units}
}

// Snapshot is the Units of a provisioned ecosystem, fixed at the moment Provision
// returned. Right for a boot path, wrong for anything that outlives one call.
func Snapshot(provisioned ecosystem.Provisioned) Units {
	units := make(staticUnits, len(provisioned.Units))
	for _, u := range provisioned.Units {
		if u.Name == "" || u.Ref == "" {
			continue
		}
		units[u.Name] = u.Ref
	}
	return units
}

// UnitsFrom is the Units of a name-to-ref map the caller already has, which is
// what a boot path holds once every unit is up.
func UnitsFrom(units map[string]ecosystem.UnitRef) Units {
	copied := make(staticUnits, len(units))
	for name, ref := range units {
		if name == "" || ref == "" {
			continue
		}
		copied[name] = ref
	}
	return copied
}

type staticUnits map[string]ecosystem.UnitRef

func (s staticUnits) Unit(name string) (ecosystem.UnitRef, bool) {
	ref, ok := s[name]
	return ref, ok
}

func (s staticUnits) Names() []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (h *Host) ResolveWorkspace(name string) (unit.Executor, bool) {
	ref, ok := h.unitRef(name)
	if !ok {
		return nil, false
	}
	return boundUnit{svc: h.svc, ref: ref}, true
}

func (h *Host) unitRef(name string) (ecosystem.UnitRef, bool) {
	if h == nil || h.svc == nil || h.units == nil {
		return "", false
	}
	if ref, ok := h.units.Unit(name); ok {
		return ref, true
	}
	names := h.units.Names()
	if strings.TrimSpace(name) == "" && len(names) == 1 {
		return h.units.Unit(names[0])
	}
	sanitized := strings.ReplaceAll(strings.TrimSpace(name), "/", "__")
	repo := sanitized
	if i := strings.LastIndex(repo, "__"); i >= 0 {
		repo = repo[i+2:]
	}
	matched := ""
	for _, candidate := range names {
		candidateRepo := candidate
		if i := strings.LastIndex(candidateRepo, "__"); i >= 0 {
			candidateRepo = candidateRepo[i+2:]
		}
		if candidate != sanitized && candidateRepo != repo && !strings.HasSuffix(candidate, "__"+repo) {
			continue
		}
		if matched != "" {
			return "", false
		}
		matched = candidate
	}
	if matched == "" {
		return "", false
	}
	return h.units.Unit(matched)
}

// WorkspaceTools returns the in-unit tool endpoint for name, or nil.
//
// Nil has two causes and they are deliberately the same answer: the workspace is
// not in this host, or the driver does not declare CapTools. A caller that has to
// degrade gets one thing to check instead of two, and the declaration is read here
// rather than type-asserted at 20 call sites — which is what the old ToolsOf(env)
// bridge existed to prevent and this preserves.
func (h *Host) WorkspaceTools(name string) unit.Tools {
	ref, ok := h.unitRef(name)
	if !ok {
		return nil
	}
	tools, ok := h.svc.(ecosystem.RunsTools)
	if !ok || !h.svc.Declaration().Supports(ecosystem.CapTools) {
		return nil
	}
	return boundTools{tools: tools, ref: ref}
}

func (h *Host) WorkspaceNames() []string {
	if h == nil || h.units == nil {
		return nil
	}
	return h.units.Names()
}

// Names is an alias for WorkspaceNames.
func (h *Host) Names() []string { return h.WorkspaceNames() }

// Resolve is an alias for ResolveWorkspace.
func (h *Host) Resolve(name string) (unit.Executor, bool) {
	return h.ResolveWorkspace(name)
}

// WaitForSetup waits while the units are still being set up, when the resolver
// knows their boot phase. A boot-time Snapshot does not: its units are ready.
func (h *Host) WaitForSetup(ctx context.Context) (time.Duration, bool) {
	if h == nil {
		return 0, false
	}
	w, ok := h.units.(core.SetupWaiter)
	if !ok {
		return 0, false
	}
	return w.WaitForSetup(ctx)
}

var (
	_ core.Host        = (*Host)(nil)
	_ core.SetupWaiter = (*Host)(nil)
)

// String describes bindings for error messages.
func (h *Host) String() string {
	return "workspaces[" + strings.Join(h.WorkspaceNames(), ", ") + "]"
}

// ErrWorkspaceNotFound is returned when a workspace key is not in this host.
var ErrWorkspaceNotFound = fmt.Errorf("workspace not found in environments group")

// boundUnit binds one unit ref to the service, and is the single place where a
// contract ExecResult becomes the port's Result.
type boundUnit struct {
	svc Provisioner
	ref ecosystem.UnitRef
}

func (b boundUnit) Exec(ctx context.Context, argv []string, workdir string) (unit.Result, error) {
	res, err := b.svc.Exec(ctx, b.ref, ecosystem.Command{Argv: argv, WorkDir: workdir})
	if err != nil {
		return unit.Result{}, err
	}
	return res, nil
}

// boundTools does the same for the tool endpoint: the contract addresses a tool by
// (ref, name), a workspace tool asks for it by name alone.
type boundTools struct {
	tools ecosystem.RunsTools
	ref   ecosystem.UnitRef
}

func (b boundTools) RunTool(ctx context.Context, name string, args json.RawMessage) (unit.ToolResult, error) {
	res, err := b.tools.RunTool(ctx, b.ref, name, args)
	if err != nil {
		// A driver that runs tools can still not have this one — nkpod answers per tool
		// name. In process that arrives as the legacy sentinel wrapped in a contract
		// error, so errors.Is still finds it; over the network the cause does not
		// travel and only the code does. Translating here is what keeps the two paths
		// telling a caller the same thing, and it is the only place holding both the
		// contract and the narrow port.
		if ecosystem.CodeOf(err) == ecosystem.CodeUnsupported {
			return unit.ToolResult{}, fmt.Errorf("%w: %s: %w", unit.ErrToolUnsupported, name, err)
		}
		return unit.ToolResult{}, err
	}
	return res, nil
}
