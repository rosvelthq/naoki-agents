package mock

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/service/core/ports/output"
)

// EnvironmentsGroup is an in-memory [output.EnvironmentsGroup] for tests.
type EnvironmentsGroup struct {
	Runtime      *Runtime
	mu           sync.Mutex
	envs         map[string]*mockEnvironment
	jobID        string
	disconnected bool
}

var _ output.EnvironmentsGroup = (*EnvironmentsGroup)(nil)

// NewEnvironmentsGroup returns a group backed by rt.
func NewEnvironmentsGroup(rt *Runtime) *EnvironmentsGroup {
	return &EnvironmentsGroup{
		Runtime: rt,
		envs:    make(map[string]*mockEnvironment),
	}
}

func (g *EnvironmentsGroup) Boot(ctx context.Context, key string, cfg output.EnvironmentConfig) (output.Environment, error) {
	if g.Runtime == nil {
		return nil, output.ErrRuntimeUnavailable
	}
	key = trim(key)
	if key == "" {
		return nil, fmt.Errorf("environment key is required")
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return nil, err
	}
	if cfg.NetworkMode == output.NetworkBridge && cfg.JobID == "" {
		return nil, output.ErrJobIDRequiredForBridge
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		return nil, output.ErrEnvironmentGroupDisconnected
	}
	if _, exists := g.envs[key]; exists {
		return nil, fmt.Errorf("environment %q already booted", key)
	}
	if g.jobID == "" {
		g.jobID = cfg.JobID
	}

	ctrCfg := environmentConfigToCreate(cfg)
	id, err := g.Runtime.Create(ctx, ctrCfg)
	if err != nil {
		return nil, err
	}
	if err := g.Runtime.Start(ctx, id); err != nil {
		_ = g.Runtime.Remove(ctx, id)
		return nil, err
	}

	env := &mockEnvironment{rt: g.Runtime, id: id, cfg: cfg, active: true}
	g.envs[key] = env
	return env, nil
}

func (g *EnvironmentsGroup) Get(key string) (output.Environment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	env, ok := g.envs[key]
	if !ok {
		return nil, fmt.Errorf("environment %q not found", key)
	}
	return env, nil
}

func (g *EnvironmentsGroup) Environments() map[string]output.Environment {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]output.Environment, len(g.envs))
	for k, v := range g.envs {
		out[k] = v
	}
	return out
}

func (g *EnvironmentsGroup) Release(key string) error {
	key = trim(key)
	if key == "" {
		return fmt.Errorf("environment key is required")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		return output.ErrEnvironmentGroupDisconnected
	}
	e, ok := g.envs[key]
	if !ok {
		return fmt.Errorf("environment %q not found", key)
	}
	delete(g.envs, key)
	if len(g.envs) == 0 {
		g.jobID = ""
	}
	e.active = false
	return nil
}

func (g *EnvironmentsGroup) Disconnect() error {
	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil
	}
	g.disconnected = true
	envs := make([]*mockEnvironment, 0, len(g.envs))
	for _, e := range g.envs {
		envs = append(envs, e)
	}
	g.envs = make(map[string]*mockEnvironment)
	g.jobID = ""
	g.mu.Unlock()
	var first error
	for _, e := range envs {
		if err := e.Disconnect(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

type mockEnvironment struct {
	rt     *Runtime
	id     string
	cfg    output.EnvironmentConfig
	active bool
}

var _ output.Environment = (*mockEnvironment)(nil)

func (e *mockEnvironment) Name() string                     { return e.id }
func (e *mockEnvironment) Config() output.EnvironmentConfig { return e.cfg }
func (e *mockEnvironment) Status() output.EnvironmentStatus {
	if e.active {
		return output.EnvironmentActive
	}
	return output.EnvironmentDisconnected
}
func (e *mockEnvironment) Exec(ctx context.Context, cmd []string, wd string) (output.ExecResult, error) {
	if !e.active {
		return output.ExecResult{}, output.ErrEnvironmentNotFound
	}
	return e.rt.Exec(ctx, e.id, cmd, wd)
}
func (e *mockEnvironment) Disconnect() error {
	if !e.active {
		return nil
	}
	_ = e.rt.Stop(context.Background(), e.id, 0)
	_ = e.rt.Remove(context.Background(), e.id)
	e.active = false
	return nil
}

func environmentConfigToCreate(cfg output.EnvironmentConfig) createConfig {
	cmd := cfg.Command
	if len(cmd) == 0 {
		cmd = []string{"/bin/sh", "-c", "while sleep 86400; do :; done"}
	}
	return createConfig{
		Image: cfg.Image, Command: cmd, Mounts: cfg.Mounts, Ports: cfg.Ports,
		Env: cfg.Env, WorkingDir: cfg.WorkingDir, Resources: cfg.Resources,
		NetworkMode: cfg.NetworkMode, Labels: cfg.Labels, JobID: cfg.JobID,
	}
}

func trim(s string) string {
	for len(s) > 0 && s[0] == ' ' {
		s = s[1:]
	}
	return s
}
