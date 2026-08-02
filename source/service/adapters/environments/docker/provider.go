package docker

import (
	"context"

	"naokiagents/service/core/ports/output"
)

// Provider implements [output.EnvironmentsProvider] against the Docker daemon.
type Provider struct {
	rt *Runtime
}

var _ output.EnvironmentsProvider = (*Provider)(nil)

// NewProvider dials Docker and returns a provider.
func NewProvider(ctx context.Context, cfg Config) (*Provider, error) {
	rt, err := New(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Provider{rt: rt}, nil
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

func (p *Provider) CopyPath(ctx context.Context, srcContainerID, dstContainerID, path string) error {
	return p.rt.CopyPath(ctx, srcContainerID, dstContainerID, path)
}

func (p *Provider) ContainerReachableAddr(ctx context.Context, containerID, jobID string, port int) (string, error) {
	return p.rt.ContainerReachableAddr(ctx, containerID, jobID, port)
}

func (p *Provider) PruneOrphanJobNetworks(ctx context.Context) error {
	return p.rt.PruneOrphanJobNetworks(ctx)
}

func (p *Provider) Close() error {
	return p.rt.Close()
}
