package sessionworkspace

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

// Group resolves workspace names to the units of the session's active
// environment, reading orc_environments every time it is asked.
//
// It used to impersonate a whole live Ecosystem: it implemented Boot (which always
// errored), Release and Disconnect (which did nothing), and handed out pod.Pod
// values whose Status() returned ACTIVE unconditionally — a readiness answer with
// nothing behind it. All of that existed only because the tools layer demanded an
// Ecosystem. It needs a name-to-ref resolver, so that is what this is.
//
// The re-read on every call is the load-bearing behaviour, not an inefficiency: a
// workspace booted earlier in the same turn has to be visible to the tools that
// run after it.
type Group struct {
	ticketID string
	envs     output.EnvironmentRepository

	// aliases maps prompt/repo names (ShortName, etc.) onto endpoint
	// container_name keys. Preview boots expose services as NAOKIFILE
	// container names (e.g. "web") while execution prompts historically
	// advertise repo ShortName (e.g. "Landing-Page").
	aliases map[string]string

	mu sync.Mutex

	// cloneWait bounds how long a tool call waits for the workspace clone; the
	// environment is RUNNING (and its preview reachable) before the repository
	// is in place, so a tool that ran then would see an empty workspace.
	cloneWait time.Duration
	clonePoll time.Duration
}

// NewGroup resolves workspace tools against the active environment for ticketID.
//
// It no longer takes a pod.Operator. Executing inside a unit is the Ecosystems
// service's job, and the host that uses this resolver already holds it.
func NewGroup(ticketID string, envs output.EnvironmentRepository) *Group {
	return &Group{ticketID: ticketID, envs: envs, cloneWait: 90 * time.Second, clonePoll: time.Second}
}

// Alias registers an alternate workspace key that resolves to the same
// endpoint as primary (an endpoint container_name). Empty names are ignored.
func (g *Group) Alias(alias, primary string) {
	alias = strings.TrimSpace(alias)
	primary = strings.TrimSpace(primary)
	if g == nil || alias == "" || primary == "" || alias == primary {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.aliases == nil {
		g.aliases = make(map[string]string)
	}
	g.aliases[alias] = primary
}

// EnvironmentID is the active environment id, which is also the ecosystem ref the
// product addresses it by. Empty when there is no running environment.
func (g *Group) EnvironmentID() ecosystem.EcosystemRef {
	row := g.activeRow(context.Background())
	if row == nil {
		return ""
	}
	return ecosystem.EcosystemRef(row.ID)
}

// Unit resolves one workspace name to the unit ref stored for it.
func (g *Group) Unit(name string) (ecosystem.UnitRef, bool) {
	g.waitForClone(context.Background())
	units := g.snapshot(context.Background())
	ref, ok := units[name]
	return ref, ok
}

// Names is every workspace name the session can reach, aliases included.
func (g *Group) Names() []string {
	units := g.snapshot(context.Background())
	out := make([]string, 0, len(units))
	for name := range units {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// waitForClone holds a tool call while the active environment is still placing
// the repository in the workspace (boot phases before "installing"). It gives up
// after cloneWait and lets the call run against whatever is there.
func (g *Group) waitForClone(ctx context.Context) {
	if g == nil || g.cloneWait <= 0 {
		return
	}
	deadline := time.Now().Add(g.cloneWait)
	for {
		row := g.activeRow(ctx)
		if row == nil || !cloning(row) || !time.Now().Before(deadline) {
			return
		}
		time.Sleep(g.clonePoll)
	}
}

func cloning(row *domainenvironment.Environment) bool {
	if row.AppStatus != domainenvironment.AppStatusStarting {
		return false
	}
	switch row.Phase {
	case domainenvironment.PhasePreparing, domainenvironment.PhaseProvisioning, domainenvironment.PhaseCloning:
		return true
	}
	return false
}

func (g *Group) activeRow(ctx context.Context) *domainenvironment.Environment {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	ticketID, envs := g.ticketID, g.envs
	g.mu.Unlock()
	if envs == nil || ticketID == "" {
		return nil
	}
	row, err := envs.GetActiveByTicketID(ctx, ticketID)
	if err != nil || row == nil || row.Status != domainenvironment.StatusRunning {
		return nil
	}
	return row
}

// snapshot reads the endpoints of the active environment. An unreadable
// repository answers with nothing rather than an error, because every caller of
// this treats "cannot resolve that workspace" and "no workspaces" the same way,
// and a tool that cannot name its workspace says so in its own words.
func (g *Group) snapshot(ctx context.Context) map[string]ecosystem.UnitRef {
	row := g.activeRow(ctx)
	if row == nil {
		return map[string]ecosystem.UnitRef{}
	}
	endpoints, err := g.envs.ListEndpointsByEnvironmentID(ctx, row.ID)
	if err != nil {
		return map[string]ecosystem.UnitRef{}
	}

	out := make(map[string]ecosystem.UnitRef, len(endpoints))
	for _, ep := range endpoints {
		if ep.ContainerName == "" || ep.ContainerRef == "" {
			continue
		}
		if _, exists := out[ep.ContainerName]; exists {
			continue
		}
		out[ep.ContainerName] = ecosystem.UnitRef(ep.ContainerRef)
	}

	g.mu.Lock()
	aliases := make(map[string]string, len(g.aliases))
	for k, v := range g.aliases {
		aliases[k] = v
	}
	g.mu.Unlock()
	for alias, primary := range aliases {
		if _, exists := out[alias]; exists {
			continue
		}
		if ref, ok := out[primary]; ok {
			out[alias] = ref
		}
	}
	return out
}
