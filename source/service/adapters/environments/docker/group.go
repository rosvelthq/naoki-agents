package docker

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

const dockerDesktopServiceName = "jobs"

// EnvironmentsGroup manages per-session environments backed by Docker containers.
type EnvironmentsGroup struct {
	rt           *Runtime
	mu           sync.Mutex
	envs         map[string]*dockerEnvironment
	jobID        string
	disconnected bool
}

var _ output.EnvironmentsGroup = (*EnvironmentsGroup)(nil)

// NewEnvironmentsGroup returns a session-scoped group over rt.
func NewEnvironmentsGroup(rt *Runtime) *EnvironmentsGroup {
	return &EnvironmentsGroup{
		rt:   rt,
		envs: make(map[string]*dockerEnvironment),
	}
}

// Boot provisions and starts an environment for key.
func (g *EnvironmentsGroup) Boot(ctx context.Context, key string, cfg output.EnvironmentConfig) (output.Environment, error) {
	if g == nil || g.rt == nil {
		return nil, output.ErrRuntimeUnavailable
	}
	key = strings.TrimSpace(key)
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
	} else 	if cfg.JobID != "" && cfg.JobID != g.jobID {
		return nil, fmt.Errorf("environment JobID %q does not match group JobID %q", cfg.JobID, g.jobID)
	}

	cfg = applyEnvironmentDefaults(cfg, g.rt.cfg)
	var err error
	cfg, err = applyEnvironmentDockerHostWorkspace(cfg, g.rt.cfg)
	if err != nil {
		return nil, err
	}
	cfg = applyEnvironmentHostBindMounts(cfg, g.rt.cfg.EnvironmentHostBindMounts)

	ctrCfg := environmentConfigToContainer(cfg)
	var networkName, containerName string
	if cfg.NetworkMode == output.NetworkBridge {
		var err error
		networkName, err = g.rt.ensureGroupNetwork(ctx, cfg.JobID)
		if err != nil {
			return nil, err
		}
		containerName = g.rt.groupContainerName(cfg.JobID, key)
		ctrCfg.Labels = withDockerDesktopGroupingLabels(ctrCfg.Labels, networkName, cfg.JobID, key)
	}
	id, err := g.rt.createSessionContainer(ctx, ctrCfg, networkName, containerName, key)
	if err != nil {
		return nil, err
	}
	if err := g.rt.Start(ctx, id); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = g.rt.Stop(cleanupCtx, id, 5*time.Second)
		_ = g.rt.Remove(cleanupCtx, id)
		return nil, err
	}

	env := &dockerEnvironment{rt: g.rt, id: id, cfg: cfg, active: true}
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

// Release drops key from the group without stopping its container.
func (g *EnvironmentsGroup) Release(key string) error {
	key = strings.TrimSpace(key)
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
	e.mu.Lock()
	e.active = false
	e.mu.Unlock()
	return nil
}

func (g *EnvironmentsGroup) Disconnect() error {
	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil
	}
	g.disconnected = true
	jobID := g.jobID
	g.jobID = ""
	envs := make([]*dockerEnvironment, 0, len(g.envs))
	for _, e := range g.envs {
		envs = append(envs, e)
	}
	g.envs = make(map[string]*dockerEnvironment)
	g.mu.Unlock()

	var first error
	for _, e := range envs {
		if err := e.Disconnect(); err != nil && first == nil {
			first = err
		}
	}
	if jobID != "" {
		if err := g.rt.removeGroupNetwork(context.Background(), jobID); err != nil && first == nil {
			first = err
		}
	}
	return first
}

type dockerEnvironment struct {
	rt     *Runtime
	id     string
	cfg    output.EnvironmentConfig
	active bool
	mu     sync.Mutex
}

var _ output.Environment = (*dockerEnvironment)(nil)

func (e *dockerEnvironment) Name() string { return e.id }

func (e *dockerEnvironment) Config() output.EnvironmentConfig { return e.cfg }

func (e *dockerEnvironment) Exec(ctx context.Context, command []string, workdir string) (output.ExecResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return output.ExecResult{}, output.ErrEnvironmentNotFound
	}
	return e.rt.Exec(ctx, e.id, command, workdir)
}

func (e *dockerEnvironment) Status() output.EnvironmentStatus {
	if e.active {
		return output.EnvironmentActive
	}
	return output.EnvironmentDisconnected
}

func (e *dockerEnvironment) Disconnect() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil
	}
	e.active = false
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = e.rt.Stop(cleanupCtx, e.id, 5*time.Second)
	return e.rt.Remove(cleanupCtx, e.id)
}

func environmentConfigToContainer(cfg output.EnvironmentConfig) containerConfig {
	cmd := cfg.Command
	if len(cmd) == 0 {
		cmd = []string{"/bin/sh", "-c", "while sleep 86400; do :; done"}
	}
	return containerConfig{
		Image:          cfg.Image,
		Command:        cmd,
		Mounts:         cfg.Mounts,
		Ports:          cfg.Ports,
		Env:            cfg.Env,
		WorkingDir:     cfg.WorkingDir,
		Resources:      cfg.Resources,
		NetworkMode:    cfg.NetworkMode,
		Labels:         cfg.Labels,
		JobID:          cfg.JobID,
		NetworkAliases: append([]string(nil), cfg.NetworkAliases...),
	}
}

func withDockerDesktopGroupingLabels(base map[string]string, networkName, groupID, key string) map[string]string {
	out := make(map[string]string, len(base)+4)
	for k, v := range base {
		out[k] = v
	}
	projectName := networkName
	if projectName == "" {
		projectName = "nenv-unknown"
	}
	out["com.docker.compose.project"] = projectName
	out["com.docker.compose.service"] = dockerDesktopServiceName
	out["com.docker.compose.oneoff"] = "False"
	out["com.docker.compose.container-number"] = "1"
	if groupID != "" {
		out["com.docker.compose.project.config_files"] = "group:" + groupID + ":" + key
	}
	return out
}
