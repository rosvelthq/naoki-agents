package docker

import (
	"context"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/pod"
)

// Provider implements [pod.Driver] against the Docker daemon.
type Provider struct {
	rt *Runtime
}

var _ pod.Driver = (*Provider)(nil)

// newProvider dials Docker and returns a provider.
func newProvider(ctx context.Context, cfg Config) (*Provider, error) {
	rt, err := newRuntime(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Provider{rt: rt}, nil
}

func (p *Provider) NewEcosystem(id pod.EcosystemID) pod.Ecosystem {
	return newEcosystem(p.rt, id)
}

func (p *Provider) List(ctx context.Context, selector map[string]string) ([]pod.Listed, error) {
	rows, err := p.rt.List(ctx, selector)
	if err != nil {
		return nil, err
	}
	out := make([]pod.Listed, len(rows))
	for i, r := range rows {
		out[i] = pod.Listed{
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

func (p *Provider) Exec(ctx context.Context, containerID string, command []string, workdir string) (pod.ExecResult, error) {
	return p.rt.Exec(ctx, containerID, command, workdir)
}

func (p *Provider) Terminal(ctx context.Context, containerID string, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error) {
	return p.rt.Terminal(ctx, containerID, opts)
}

func (p *Provider) CopyPath(ctx context.Context, srcContainerID, dstContainerID, path string) error {
	return p.rt.CopyPath(ctx, srcContainerID, dstContainerID, path)
}

func (p *Provider) ReachableAddr(ctx context.Context, runtimeID string, ecosystemID pod.EcosystemID, port int) (string, error) {
	return p.rt.ContainerReachableAddr(ctx, runtimeID, string(ecosystemID), port)
}

func (p *Provider) PruneOrphanNets(ctx context.Context) error {
	return p.rt.PruneOrphanJobNetworks(ctx)
}

func (p *Provider) Close() error {
	return p.rt.Close()
}
