package docker

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/pod"
)

const dockerDesktopServiceName = "jobs"

// Ecosystem manages per-session environments backed by Docker containers.
type Ecosystem struct {
	rt           *Runtime
	mu           sync.Mutex
	envs         map[string]*dockerPod
	id           pod.EcosystemID
	jobID        string
	disconnected bool
}

var _ pod.Ecosystem = (*Ecosystem)(nil)

func (g *Ecosystem) ID() pod.EcosystemID { return g.id }

// newEcosystem returns a session-scoped group over rt.
func newEcosystem(rt *Runtime, id pod.EcosystemID) *Ecosystem {
	return &Ecosystem{
		rt:    rt,
		id:    id,
		jobID: string(id),
		envs:  make(map[string]*dockerPod),
	}
}

// Boot provisions and starts an environment for key.
func (g *Ecosystem) Boot(ctx context.Context, key string, cfg pod.Spec) (pod.Pod, error) {
	if g == nil || g.rt == nil {
		return nil, pod.ErrDriverUnavailable
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("environment key is required")
	}
	if err := cfg.NetMode.Validate(); err != nil {
		return nil, err
	}
	ecoID := g.id
	if ecoID == "" {
		ecoID = cfg.EcosystemID
	}
	if cfg.NetMode == pod.NetBridge && ecoID == "" {
		return nil, pod.ErrEcosystemIDRequiredForBridge
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		return nil, pod.ErrEcosystemDisconnected
	}
	if _, exists := g.envs[key]; exists {
		return nil, fmt.Errorf("environment %q already booted", key)
	}
	if g.id == "" && ecoID != "" {
		g.id = ecoID
		g.jobID = string(ecoID)
	} else if ecoID != "" && ecoID != g.id {
		return nil, fmt.Errorf("pod EcosystemID %q does not match ecosystem %q", ecoID, g.id)
	}

	cfg = applyEnvironmentDefaults(cfg, g.rt.cfg)
	var err error
	cfg, err = applyEnvironmentDockerHostWorkspace(cfg, g.rt.cfg)
	if err != nil {
		return nil, err
	}
	cfg = applyEnvironmentHostBindMounts(cfg, g.rt.cfg.EnvironmentHostBindMounts)

	ctrCfg := environmentConfigToContainer(cfg, ecoID)
	var networkName, containerName string
	if cfg.NetMode == pod.NetBridge {
		var err error
		networkName, err = g.rt.ensureGroupNetwork(ctx, string(ecoID))
		if err != nil {
			return nil, err
		}
		containerName = g.rt.groupContainerName(string(ecoID), key)
		ctrCfg.Labels = withDockerDesktopGroupingLabels(ctrCfg.Labels, networkName, string(ecoID), key)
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

	env := &dockerPod{rt: g.rt, id: id, key: key, cfg: cfg, active: true}
	g.envs[key] = env
	return env, nil
}

func (g *Ecosystem) Get(key string) (pod.Pod, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	env, ok := g.envs[key]
	if !ok {
		return nil, fmt.Errorf("environment %q not found", key)
	}
	return env, nil
}

func (g *Ecosystem) Pods() map[string]pod.Pod {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]pod.Pod, len(g.envs))
	for k, v := range g.envs {
		out[k] = v
	}
	return out
}

// Release drops key from the group without stopping its container.
func (g *Ecosystem) Release(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("environment key is required")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		return pod.ErrEcosystemDisconnected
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

func (g *Ecosystem) Disconnect() error {
	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil
	}
	g.disconnected = true
	jobID := g.jobID
	g.jobID = ""
	envs := make([]*dockerPod, 0, len(g.envs))
	for _, e := range g.envs {
		envs = append(envs, e)
	}
	g.envs = make(map[string]*dockerPod)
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

type dockerPod struct {
	rt     *Runtime
	id     string
	key    string
	cfg    pod.Spec
	active bool
	mu     sync.Mutex
}

var _ pod.Pod = (*dockerPod)(nil)

func (e *dockerPod) Key() string { return e.key }

func (e *dockerPod) Ref() string { return e.id }

func (e *dockerPod) Spec() pod.Spec { return e.cfg }

func (e *dockerPod) Exec(ctx context.Context, command []string, workdir string) (pod.ExecResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return pod.ExecResult{}, pod.ErrPodNotFound
	}
	return e.rt.Exec(ctx, e.id, command, workdir)
}

func (e *dockerPod) Terminal(ctx context.Context, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil, pod.ErrPodNotFound
	}
	return e.rt.Terminal(ctx, e.id, opts)
}

func (e *dockerPod) Status() pod.Status {
	if e.active {
		return pod.StatusActive
	}
	return pod.StatusDisconnected
}

func (e *dockerPod) Disconnect() error {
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

func environmentConfigToContainer(cfg pod.Spec, ecoID pod.EcosystemID) containerConfig {
	cmd := cfg.Command
	if len(cmd) == 0 {
		cmd = []string{"/bin/sh", "-c", "while sleep 86400; do :; done"}
	}
	return containerConfig{
		Image:          cfg.Image,
		Command:        cmd,
		Mounts:         cfg.Mounts,
		Ports:          cfg.Ports,
		Env:            cfg.Variables,
		WorkingDir:     cfg.WorkingDir,
		Resources:      cfg.Resources,
		NetworkMode:    cfg.NetMode,
		Labels:         cfg.Labels,
		JobID:          string(ecoID),
		NetworkAliases: append([]string(nil), cfg.Aliases...),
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
