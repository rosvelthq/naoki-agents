package sessionworkspace

import (
	"context"
	"fmt"
	"strings"
	"sync"

	agentlooptools "naokiagents/service/core/application/library/tools"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

// Group is a live Ecosystem backed by orc_environments endpoints.
// Resolve/Get re-read RUNNING state so tools work in the same turn after boot.
type Group struct {
	ticketID string
	envs     output.EnvironmentRepository
	provider pod.Operator

	// aliases maps prompt/repo names (ShortName, etc.) onto endpoint
	// container_name keys. Preview boots expose services as NAOKIFILE
	// container names (e.g. "web") while execution prompts historically
	// advertise repo ShortName (e.g. "Landing-Page").
	aliases map[string]string

	// ecosystemID is the active product-environment id used as isolation scope.
	ecosystemID pod.EcosystemID

	mu sync.Mutex
}

// NewGroup attaches workspace tools to the active environment for ticketID.
func NewGroup(ticketID string, envs output.EnvironmentRepository, provider pod.Operator) *Group {
	return &Group{ticketID: ticketID, envs: envs, provider: provider}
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

var _ pod.Ecosystem = (*Group)(nil)

// ID returns the active environment id used as Ecosystem isolation scope.
// It refreshes from the repository so callers do not need a prior Pods/Get.
func (g *Group) ID() pod.EcosystemID {
	if g == nil {
		return ""
	}
	g.mu.Lock()
	ticketID, envs := g.ticketID, g.envs
	g.mu.Unlock()
	if envs == nil || ticketID == "" {
		g.mu.Lock()
		g.ecosystemID = ""
		g.mu.Unlock()
		return ""
	}
	row, err := envs.GetActiveByTicketID(context.Background(), ticketID)
	g.mu.Lock()
	defer g.mu.Unlock()
	if err != nil || row == nil || row.Status != domainenvironment.StatusRunning {
		g.ecosystemID = ""
		return ""
	}
	g.ecosystemID = pod.EcosystemID(row.ID)
	return g.ecosystemID
}

func (g *Group) Boot(context.Context, string, pod.Spec) (pod.Pod, error) {
	return nil, fmt.Errorf("sessionworkspace: Boot is not supported; use naoki_enable_workspace")
}

func (g *Group) Get(key string) (pod.Pod, error) {
	envs, err := g.snapshot(context.Background())
	if err != nil {
		return nil, err
	}
	env, ok := envs[key]
	if !ok {
		return nil, fmt.Errorf("workspace %q not found in session environment", key)
	}
	return env, nil
}

func (g *Group) Pods() map[string]pod.Pod {
	envs, err := g.snapshot(context.Background())
	if err != nil {
		return map[string]pod.Pod{}
	}
	return envs
}

func (g *Group) Release(string) error { return nil }

func (g *Group) Disconnect() error { return nil }

func (g *Group) snapshot(ctx context.Context) (map[string]pod.Pod, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.envs == nil || g.provider == nil || g.ticketID == "" {
		return map[string]pod.Pod{}, nil
	}
	row, err := g.envs.GetActiveByTicketID(ctx, g.ticketID)
	if err != nil {
		return nil, err
	}
	if row == nil || row.Status != domainenvironment.StatusRunning {
		g.ecosystemID = ""
		return map[string]pod.Pod{}, nil
	}
	g.ecosystemID = pod.EcosystemID(row.ID)
	endpoints, err := g.envs.ListEndpointsByEnvironmentID(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]pod.Pod)
	for _, ep := range endpoints {
		name := ep.ContainerName
		ref := ep.ContainerRef
		if name == "" || ref == "" {
			continue
		}
		if _, exists := out[name]; exists {
			continue
		}
		out[name] = &attachedPod{
			name:     name,
			ref:      ref,
			provider: g.provider,
			cfg: pod.Spec{
				WorkingDir:  agentlooptools.WorkspacePath,
				NetMode:     pod.NetBridge,
				EcosystemID: pod.EcosystemID(row.ID),
			},
		}
	}
	for alias, primary := range g.aliases {
		if _, exists := out[alias]; exists {
			continue
		}
		if env, ok := out[primary]; ok {
			out[alias] = env
		}
	}
	return out, nil
}

type attachedPod struct {
	name     string
	ref      string
	provider pod.Operator
	cfg      pod.Spec
}

var _ pod.Pod = (*attachedPod)(nil)

func (e *attachedPod) Key() string    { return e.name }
func (e *attachedPod) Ref() string    { return e.ref }
func (e *attachedPod) Spec() pod.Spec { return e.cfg }
func (e *attachedPod) Status() pod.Status { return pod.StatusActive }
func (e *attachedPod) Disconnect() error  { return nil }

func (e *attachedPod) Exec(ctx context.Context, command []string, workdir string) (pod.ExecResult, error) {
	if e.provider == nil {
		return pod.ExecResult{}, pod.ErrDriverUnavailable
	}
	return e.provider.Exec(ctx, e.ref, command, workdir)
}
