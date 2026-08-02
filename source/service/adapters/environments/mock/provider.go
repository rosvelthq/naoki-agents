package mock

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
)

// Provider implements [output.EnvironmentsProvider] in memory.
type Provider struct {
	rt *Runtime
}

var _ output.EnvironmentsProvider = (*Provider)(nil)

// NewProvider returns an in-memory provider.
func NewProvider() *Provider {
	return &Provider{rt: &Runtime{}}
}

func (p *Provider) NewGroup() output.EnvironmentsGroup {
	return NewEnvironmentsGroup(p.rt)
}

func (p *Provider) List(ctx context.Context, selector map[string]string) ([]output.ListedEnvironment, error) {
	rows, err := p.rt.List(ctx, selector)
	if err != nil {
		return nil, err
	}
	out := make([]output.ListedEnvironment, len(rows))
	for i, r := range rows {
		out[i] = output.ListedEnvironment{
			ID:        r.ID,
			Labels:    r.Labels,
			CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (p *Provider) Remove(ctx context.Context, id string) error {
	_ = p.rt.Stop(ctx, id, 0)
	return p.rt.Remove(ctx, id)
}

func (p *Provider) ExecContainer(ctx context.Context, containerID string, command []string, workdir string) (output.ExecResult, error) {
	return p.rt.Exec(ctx, containerID, command, workdir)
}

// CopyPath is a no-op: the mock runtime has no filesystem to copy.
func (p *Provider) CopyPath(context.Context, string, string, string) error { return nil }

func (p *Provider) ContainerReachableAddr(_ context.Context, _ string, _ string, port int) (string, error) { // jobID ignored
	if port <= 0 {
		port = 8080
	}
	return fmt.Sprintf("127.0.0.1:%d", port), nil
}

func (p *Provider) PruneOrphanJobNetworks(context.Context) error {
	return nil
}

func (p *Provider) Close() error {
	return nil
}
