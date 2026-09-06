package sessionworkspace

import (
	"context"
	"fmt"
	"strings"
	"sync"

	agentlooptools "naokiagents/service/core/application/library/tools"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

// Group is a live EnvironmentsGroup backed by orc_environments endpoints.
// Resolve/Get re-read RUNNING state so tools work in the same turn after boot.
type Group struct {
	ticketID string
	envs     output.EnvironmentRepository
	provider output.EnvironmentsProvider

	// aliases maps prompt/repo names (ShortName, etc.) onto endpoint
	// container_name keys. Preview boots expose services as NAOKIFILE
	// container names (e.g. "web") while execution prompts historically
	// advertise repo ShortName (e.g. "Landing-Page").
	aliases map[string]string

	mu sync.Mutex
}

// NewGroup attaches workspace tools to the active environment for ticketID.
func NewGroup(ticketID string, envs output.EnvironmentRepository, provider output.EnvironmentsProvider) *Group {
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

var _ output.EnvironmentsGroup = (*Group)(nil)

func (g *Group) Boot(context.Context, string, output.EnvironmentConfig) (output.Environment, error) {
	return nil, fmt.Errorf("sessionworkspace: Boot is not supported; use naoki_enable_workspace")
}

func (g *Group) Get(key string) (output.Environment, error) {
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

func (g *Group) Environments() map[string]output.Environment {
	envs, err := g.snapshot(context.Background())
	if err != nil {
		return map[string]output.Environment{}
	}
	return envs
}

func (g *Group) Release(string) error { return nil }

func (g *Group) Disconnect() error { return nil }

func (g *Group) snapshot(ctx context.Context) (map[string]output.Environment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.envs == nil || g.provider == nil || g.ticketID == "" {
		return map[string]output.Environment{}, nil
	}
	row, err := g.envs.GetActiveByTicketID(ctx, g.ticketID)
	if err != nil {
		return nil, err
	}
	if row == nil || row.Status != domainenvironment.StatusRunning {
		return map[string]output.Environment{}, nil
	}
	endpoints, err := g.envs.ListEndpointsByEnvironmentID(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]output.Environment)
	for _, ep := range endpoints {
		name := ep.ContainerName
		ref := ep.ContainerRef
		if name == "" || ref == "" {
			continue
		}
		if _, exists := out[name]; exists {
			continue
		}
		out[name] = &attachedEnvironment{
			name:     name,
			ref:      ref,
			provider: g.provider,
			cfg: output.EnvironmentConfig{
				WorkingDir:  agentlooptools.WorkspacePath,
				NetworkMode: output.NetworkBridge,
				JobID:       row.ID,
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

type attachedEnvironment struct {
	name     string
	ref      string
	provider output.EnvironmentsProvider
	cfg      output.EnvironmentConfig
}

var _ output.Environment = (*attachedEnvironment)(nil)

func (e *attachedEnvironment) Name() string                      { return e.name }
func (e *attachedEnvironment) Config() output.EnvironmentConfig  { return e.cfg }
func (e *attachedEnvironment) Status() output.EnvironmentStatus  { return output.EnvironmentActive }
func (e *attachedEnvironment) Disconnect() error                 { return nil }

func (e *attachedEnvironment) Exec(ctx context.Context, command []string, workdir string) (output.ExecResult, error) {
	if e.provider == nil {
		return output.ExecResult{}, output.ErrRuntimeUnavailable
	}
	return e.provider.ExecContainer(ctx, e.ref, command, workdir)
}
