package microvm

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

type environmentsGroup struct {
	provider     *Provider
	mu           sync.Mutex
	envs         map[string]*environment
	projectID    string
	created      bool
	disconnected bool
}

type environment struct {
	group     *environmentsGroup
	projectID string
	key       string
	host      string
	ports     []int
	cfg       output.EnvironmentConfig
	mu        sync.RWMutex
	active    bool
}

var _ output.EnvironmentsGroup = (*environmentsGroup)(nil)
var _ output.Environment = (*environment)(nil)

func newEnvironmentsGroup(provider *Provider) *environmentsGroup {
	return &environmentsGroup{
		provider: provider,
		envs:     make(map[string]*environment),
	}
}

func (g *environmentsGroup) Boot(
	ctx context.Context,
	key string,
	cfg output.EnvironmentConfig,
) (output.Environment, error) {
	if g == nil || g.provider == nil {
		return nil, output.ErrRuntimeUnavailable
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("environment key is required")
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return nil, err
	}
	if cfg.NetworkMode != output.NetworkBridge {
		return nil, fmt.Errorf("microvm provider requires bridge network mode")
	}
	if cfg.JobID == "" {
		return nil, output.ErrJobIDRequiredForBridge
	}
	if strings.TrimSpace(cfg.Image) == "" {
		return nil, fmt.Errorf("environment image is required")
	}

	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil, output.ErrEnvironmentGroupDisconnected
	}
	if _, exists := g.envs[key]; exists {
		g.mu.Unlock()
		return nil, fmt.Errorf("environment %q already booted", key)
	}
	if g.projectID == "" {
		g.projectID = cfg.JobID
	} else if cfg.JobID != g.projectID {
		g.mu.Unlock()
		return nil, fmt.Errorf("environment JobID %q does not match group JobID %q", cfg.JobID, g.projectID)
	}
	if g.created && len(g.envs) > 0 {
		g.mu.Unlock()
		return nil, fmt.Errorf("microvm v0 supports one environment per group")
	}
	g.mu.Unlock()

	bootCtx, cancel := context.WithTimeout(ctx, g.provider.cfg.ProvisionTimeout)
	defer cancel()

	project, err := g.provider.client.create(bootCtx, g.projectID, buildCreateRequest(key, cfg, g.provider.cfg.TTLMinutes))
	if err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}
	g.mu.Lock()
	g.created = true
	g.mu.Unlock()

	if project.Status != "running" {
		if project.Status == "failed" || project.Status == "destroy_failed" {
			reason := strings.TrimSpace(project.Error)
			if reason == "" {
				for i := range project.Environments {
					if errMsg := strings.TrimSpace(project.Environments[i].Error); errMsg != "" {
						reason = errMsg
						break
					}
				}
			}
			if reason == "" {
				reason = "project failed to start"
			}
			return nil, fmt.Errorf("boot environment %q: %s", key, reason)
		}
		project, err = waitUntilRunning(bootCtx, g.provider.client, g.projectID, g.provider.cfg.PollInterval)
		if err != nil {
			return nil, err
		}
	}

	var matched *environmentResponse
	for i := range project.Environments {
		if project.Environments[i].Name == key {
			matched = &project.Environments[i]
			break
		}
	}
	if matched == nil {
		return nil, fmt.Errorf("boot environment %q: missing from node-agent response", key)
	}
	if matched.Status != "running" {
		reason := strings.TrimSpace(matched.Error)
		if reason == "" {
			reason = "environment failed to start"
		}
		return nil, fmt.Errorf("boot environment %q: %s", key, reason)
	}

	env := &environment{
		group:     g,
		projectID: g.projectID,
		key:       key,
		host:      matched.Host,
		ports:     matched.Ports,
		cfg:       cfg,
		active:    true,
	}
	g.mu.Lock()
	g.envs[key] = env
	g.mu.Unlock()
	return env, nil
}

func buildCreateRequest(key string, cfg output.EnvironmentConfig, ttl int) createRequest {
	port := 8022
	if len(cfg.Ports) > 0 {
		port = int(cfg.Ports[0].EnvironmentPort)
		if port == 0 {
			port = int(cfg.Ports[0].HostPort)
		}
	}
	mem := int(cfg.Resources.MemoryBytes)
	if mem <= 0 {
		mem = 512 * 1024 * 1024
	}
	cpu := int(cfg.Resources.CPUCores)
	if cpu <= 0 {
		cpu = 1
	}
	return createRequest{
		TTLMinutes: ttl,
		Environments: []environmentRequest{{
			Name:       key,
			Image:      cfg.Image,
			Ports:      []portRequest{{Port: port, Protocol: "tcp"}},
			CPU:        cpu,
			Memory:     mem,
			Env:        cfg.Env,
			Command:    cfg.Command,
			WorkingDir: cfg.WorkingDir,
		}},
	}
}

func waitUntilRunning(
	ctx context.Context,
	c *client,
	projectID string,
	interval time.Duration,
) (projectResponse, error) {
	if interval <= 0 {
		interval = defaultPollInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		project, err := c.get(ctx, projectID)
		if err != nil {
			return projectResponse{}, err
		}
		switch project.Status {
		case "running":
			return project, nil
		case "failed", "destroy_failed":
			reason := strings.TrimSpace(project.Error)
			if reason == "" {
				reason = "project failed"
			}
			return projectResponse{}, fmt.Errorf("%w: %s", output.ErrInfrastructure, reason)
		}
		select {
		case <-ctx.Done():
			return projectResponse{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (g *environmentsGroup) Get(key string) (output.Environment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	env, ok := g.envs[key]
	if !ok {
		return nil, fmt.Errorf("environment %q not found", key)
	}
	return env, nil
}

func (g *environmentsGroup) Environments() map[string]output.Environment {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]output.Environment, len(g.envs))
	for k, v := range g.envs {
		out[k] = v
	}
	return out
}

func (g *environmentsGroup) Release(key string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.envs[key]; !ok {
		return fmt.Errorf("environment %q not found", key)
	}
	delete(g.envs, key)
	return nil
}

func (g *environmentsGroup) Disconnect() error {
	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil
	}
	projectID := g.projectID
	g.disconnected = true
	for _, env := range g.envs {
		env.mu.Lock()
		env.active = false
		env.mu.Unlock()
	}
	g.mu.Unlock()

	if projectID == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.provider.cfg.DeleteTimeout)
	defer cancel()
	return g.provider.client.destroy(ctx, projectID)
}

func (e *environment) Name() string { return e.projectID + ":" + e.key }

func (e *environment) Config() output.EnvironmentConfig { return e.cfg }

func (e *environment) Exec(
	ctx context.Context,
	command []string,
	workdir string,
) (output.ExecResult, error) {
	e.mu.RLock()
	active := e.active
	e.mu.RUnlock()
	if !active {
		return output.ExecResult{}, output.ErrEnvironmentGroupDisconnected
	}
	if len(command) == 0 {
		return output.ExecResult{}, fmt.Errorf("exec command is required")
	}
	return e.group.provider.exec(ctx, e.projectID, e.key, command, workdir)
}

func (e *environment) Status() output.EnvironmentStatus {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.active {
		return output.EnvironmentActive
	}
	return output.EnvironmentDisconnected
}

func (e *environment) Disconnect() error {
	e.mu.Lock()
	e.active = false
	e.mu.Unlock()
	return nil
}
