package mock

import (
	"context"
	"fmt"
	"strings"
	"sync"

	ecosystemcontract "naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/pod"
)

// Provider implements [pod.Driver] in memory.
type Provider struct {
	rt *Runtime
}

var _ pod.Driver = (*Provider)(nil)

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

func (p *Provider) Exec(ctx context.Context, runtimeID string, command []string, workdir string) (pod.ExecResult, error) {
	return p.rt.Exec(ctx, runtimeID, command, workdir)
}

func (p *Provider) Terminal(ctx context.Context, runtimeID string, opts ecosystemcontract.TerminalOptions) (ecosystemcontract.TerminalSession, error) {
	return p.rt.Terminal(ctx, runtimeID, opts)
}

func (p *Provider) CopyPath(context.Context, string, string, string) error { return nil }

func (p *Provider) ReachableAddr(_ context.Context, _ string, _ pod.EcosystemID, port int) (string, error) {
	if port <= 0 {
		port = 8080
	}
	return fmt.Sprintf("127.0.0.1:%d", port), nil
}

func (p *Provider) PruneOrphanNets(context.Context) error {
	return nil
}

func (p *Provider) Close() error {
	return nil
}

type ecosystem struct {
	rt           *Runtime
	id           pod.EcosystemID
	mu           sync.Mutex
	pods         map[string]*mockPod
	disconnected bool
}

func newEcosystem(rt *Runtime, id pod.EcosystemID) *ecosystem {
	return &ecosystem{
		rt:   rt,
		id:   id,
		pods: make(map[string]*mockPod),
	}
}

var _ pod.Ecosystem = (*ecosystem)(nil)

func (g *ecosystem) ID() pod.EcosystemID { return g.id }

func (g *ecosystem) Boot(ctx context.Context, key string, spec pod.Spec) (pod.Pod, error) {
	if g.rt == nil {
		return nil, pod.ErrDriverUnavailable
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("pod key is required")
	}
	if err := spec.NetMode.Validate(); err != nil {
		return nil, err
	}
	ecoID := g.id
	if ecoID == "" {
		ecoID = spec.EcosystemID
	}
	if spec.NetMode == pod.NetBridge && ecoID == "" {
		return nil, pod.ErrEcosystemIDRequiredForBridge
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		return nil, pod.ErrEcosystemDisconnected
	}
	if _, exists := g.pods[key]; exists {
		return nil, fmt.Errorf("pod %q already booted", key)
	}
	if g.id == "" && ecoID != "" {
		g.id = ecoID
	} else if ecoID != "" && ecoID != g.id {
		return nil, fmt.Errorf("pod EcosystemID %q does not match ecosystem %q", ecoID, g.id)
	}

	ctrCfg := specToCreate(spec, string(ecoID))
	id, err := g.rt.Create(ctx, ctrCfg)
	if err != nil {
		return nil, err
	}
	if err := g.rt.Start(ctx, id); err != nil {
		_ = g.rt.Remove(ctx, id)
		return nil, err
	}

	p := &mockPod{rt: g.rt, id: id, key: key, spec: spec, active: true}
	g.pods[key] = p
	return p, nil
}

func (g *ecosystem) Get(key string) (pod.Pod, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	p, ok := g.pods[key]
	if !ok {
		return nil, fmt.Errorf("pod %q not found", key)
	}
	return p, nil
}

func (g *ecosystem) Pods() map[string]pod.Pod {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]pod.Pod, len(g.pods))
	for k, v := range g.pods {
		out[k] = v
	}
	return out
}

func (g *ecosystem) Release(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("pod key is required")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		return pod.ErrEcosystemDisconnected
	}
	p, ok := g.pods[key]
	if !ok {
		return fmt.Errorf("pod %q not found", key)
	}
	delete(g.pods, key)
	p.active = false
	return nil
}

func (g *ecosystem) Disconnect() error {
	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil
	}
	g.disconnected = true
	pods := make([]*mockPod, 0, len(g.pods))
	for _, p := range g.pods {
		pods = append(pods, p)
	}
	g.pods = make(map[string]*mockPod)
	g.mu.Unlock()
	var first error
	for _, p := range pods {
		if err := p.Disconnect(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

type mockPod struct {
	rt     *Runtime
	id     string
	key    string
	spec   pod.Spec
	active bool
}

var _ pod.Pod = (*mockPod)(nil)

func (e *mockPod) Key() string    { return e.key }
func (e *mockPod) Ref() string    { return e.id }
func (e *mockPod) Spec() pod.Spec { return e.spec }
func (e *mockPod) Status() pod.Status {
	if e.active {
		return pod.StatusActive
	}
	return pod.StatusDisconnected
}
func (e *mockPod) Exec(ctx context.Context, cmd []string, wd string) (pod.ExecResult, error) {
	if !e.active {
		return pod.ExecResult{}, pod.ErrPodNotFound
	}
	return e.rt.Exec(ctx, e.id, cmd, wd)
}
func (e *mockPod) Terminal(ctx context.Context, opts ecosystemcontract.TerminalOptions) (ecosystemcontract.TerminalSession, error) {
	if !e.active {
		return nil, pod.ErrPodNotFound
	}
	return e.rt.Terminal(ctx, e.id, opts)
}
func (e *mockPod) Disconnect() error {
	if !e.active {
		return nil
	}
	_ = e.rt.Stop(context.Background(), e.id, 0)
	_ = e.rt.Remove(context.Background(), e.id)
	e.active = false
	return nil
}

func specToCreate(spec pod.Spec, ecosystemID string) createConfig {
	cmd := spec.Command
	if len(cmd) == 0 {
		cmd = []string{"/bin/sh", "-c", "while sleep 86400; do :; done"}
	}
	return createConfig{
		Image: spec.Image, Command: cmd, Mounts: spec.Mounts, Ports: spec.Ports,
		Env: spec.Variables, WorkingDir: spec.WorkingDir, Resources: spec.Resources,
		NetworkMode: spec.NetMode, Labels: spec.Labels, JobID: ecosystemID,
	}
}
