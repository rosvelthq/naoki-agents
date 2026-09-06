package microvm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

const bootCoalesceWindow = 50 * time.Millisecond

type environmentsGroup struct {
	provider     *Provider
	mu           sync.Mutex
	envs         map[string]*environment
	projectID    string
	disconnected bool

	pending    []pendingBoot
	coalescing bool
}

type pendingBoot struct {
	key    string
	cfg    output.EnvironmentConfig
	result chan bootOutcome
}

type bootOutcome struct {
	env output.Environment
	err error
}

var _ output.EnvironmentsGroup = (*environmentsGroup)(nil)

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

	outcome := make(chan bootOutcome, 1)

	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil, output.ErrEnvironmentGroupDisconnected
	}
	if _, exists := g.envs[key]; exists {
		g.mu.Unlock()
		return nil, fmt.Errorf("environment %q already booted", key)
	}
	for _, pending := range g.pending {
		if pending.key == key {
			g.mu.Unlock()
			return nil, fmt.Errorf("environment %q already booted", key)
		}
	}
	if g.projectID == "" {
		g.projectID = cfg.JobID
	} else if cfg.JobID != g.projectID {
		g.mu.Unlock()
		return nil, fmt.Errorf(
			"environment JobID %q does not match group JobID %q",
			cfg.JobID,
			g.projectID,
		)
	}

	g.pending = append(g.pending, pendingBoot{key: key, cfg: cfg, result: outcome})
	leader := !g.coalescing
	if leader {
		g.coalescing = true
	}
	g.mu.Unlock()

	if leader {
		timer := time.NewTimer(bootCoalesceWindow)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			g.abortPending(ctx.Err())
			return nil, ctx.Err()
		}
		g.flushPending(ctx)
	}

	select {
	case out := <-outcome:
		return out.env, out.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (g *environmentsGroup) abortPending(err error) {
	g.mu.Lock()
	pending := g.pending
	g.pending = nil
	g.coalescing = false
	g.mu.Unlock()
	for _, item := range pending {
		item.result <- bootOutcome{err: err}
	}
}

func (g *environmentsGroup) flushPending(ctx context.Context) {
	g.mu.Lock()
	pending := g.pending
	g.pending = nil
	g.coalescing = false
	projectID := g.projectID
	g.mu.Unlock()

	if len(pending) == 0 {
		return
	}

	requests := make([]environmentRequest, 0, len(pending))
	for _, item := range pending {
		req := environmentRequestFromConfig(item.key, item.cfg)
		req.Image = resolvePullRef(
			g.provider.cfg.OCIPullRegistryHost,
			g.provider.cfg.OCIPullRepository,
			req.Image,
		)
		requests = append(requests, req)
	}

	created, createErr := g.provider.client.create(ctx, projectID, createRequest{
		Environments: requests,
		TTLMinutes:   g.provider.cfg.TTLMinutes,
	})
	if createErr != nil {
		accepted := make(map[string]bool, len(pending))
		for _, item := range pending {
			if g.environmentAlreadyAccepted(ctx, item.key, createErr) {
				accepted[item.key] = true
			}
		}
		if len(accepted) != len(pending) {
			for _, item := range pending {
				item.result <- bootOutcome{err: fmt.Errorf(
					"boot environment %q: %w",
					item.key,
					createErr,
				)}
			}
			return
		}
	}

	responses, waitErr := responsesFromCreate(ctx, g, created, keysOf(pending), createErr)
	if waitErr != nil {
		for _, item := range pending {
			item.result <- bootOutcome{err: waitErr}
		}
		return
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		for _, item := range pending {
			item.result <- bootOutcome{err: output.ErrEnvironmentGroupDisconnected}
		}
		return
	}

	for _, item := range pending {
		response, ok := responses[item.key]
		if !ok {
			item.result <- bootOutcome{err: fmt.Errorf(
				"boot environment %q: missing from nknode response",
				item.key,
			)}
			continue
		}
		env := &environment{
			group:          g,
			projectID:      projectID,
			key:            item.key,
			host:           response.Host,
			containerPorts: append([]int(nil), response.ContainerPorts...),
			publishedHost:  strings.TrimSpace(response.PublishedHost),
			publishedPorts: append([]int(nil), response.PublishedPorts...),
			cfg:            item.cfg,
			active:         true,
		}
		if len(env.containerPorts) == 0 {
			env.containerPorts = append([]int(nil), response.Ports...)
		}
		g.envs[item.key] = env
		item.result <- bootOutcome{env: env}
	}
}

func keysOf(pending []pendingBoot) []string {
	keys := make([]string, len(pending))
	for i, item := range pending {
		keys[i] = item.key
	}
	return keys
}

func (g *environmentsGroup) environmentAlreadyAccepted(
	ctx context.Context,
	key string,
	createErr error,
) bool {
	var apiErr *apiError
	if !errors.As(createErr, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		return false
	}
	project, err := g.provider.client.get(ctx, g.projectID)
	if err != nil {
		return false
	}
	for _, env := range project.Environments {
		if env.Name == key {
			return true
		}
	}
	return false
}

func responsesFromCreate(
	ctx context.Context,
	g *environmentsGroup,
	created projectResponse,
	keys []string,
	createErr error,
) (map[string]environmentResponse, error) {
	if createErr == nil && created.Status == "running" {
		found := make(map[string]environmentResponse, len(keys))
		for _, env := range created.Environments {
			if env.Status != "running" {
				reason := strings.TrimSpace(env.Error)
				if reason == "" {
					reason = "environment failed to start"
				}
				return nil, fmt.Errorf(
					"boot environment %q: %w: %s",
					env.Name,
					output.ErrInfrastructure,
					reason,
				)
			}
			found[env.Name] = env
		}
		for _, key := range keys {
			if _, ok := found[key]; !ok {
				return nil, fmt.Errorf(
					"boot environment %q: missing from nknode response",
					key,
				)
			}
		}
		return found, nil
	}

	if createErr == nil {
		reason := strings.TrimSpace(created.Error)
		if reason == "" {
			reason = "project failed to start"
		}
		return nil, fmt.Errorf("boot environments: %w: %s", output.ErrInfrastructure, reason)
	}

	pollCtx, cancel := boundedContext(ctx, g.provider.cfg.ProvisionTimeout)
	defer cancel()
	return g.waitForEnvironments(pollCtx, keys)
}

func (g *environmentsGroup) waitForEnvironments(
	ctx context.Context,
	keys []string,
) (map[string]environmentResponse, error) {
	want := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		want[key] = struct{}{}
	}

	ticker := time.NewTicker(g.provider.cfg.PollInterval)
	defer ticker.Stop()

	for {
		project, err := g.provider.client.get(ctx, g.projectID)
		if err != nil {
			return nil, fmt.Errorf("poll environments: %w", err)
		}
		if project.Status == "failed" || project.Status == "destroy_failed" {
			reason := strings.TrimSpace(project.Error)
			if reason == "" {
				reason = "project failed"
			}
			return nil, fmt.Errorf("boot environments: %w: %s", output.ErrInfrastructure, reason)
		}

		found := make(map[string]environmentResponse, len(want))
		for _, env := range project.Environments {
			if _, ok := want[env.Name]; !ok {
				continue
			}
			switch env.Status {
			case "running":
				found[env.Name] = env
			case "failed":
				reason := strings.TrimSpace(env.Error)
				if reason == "" {
					reason = "environment failed"
				}
				return nil, fmt.Errorf(
					"boot environment %q: %w: %s",
					env.Name,
					output.ErrInfrastructure,
					reason,
				)
			}
		}
		if len(found) == len(want) {
			return found, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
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
	env, ok := g.envs[key]
	if !ok {
		return fmt.Errorf("environment %q not found", key)
	}
	delete(g.envs, key)
	env.setActive(false)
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
		env.setActive(false)
	}
	g.mu.Unlock()

	if projectID == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.provider.cfg.DeleteTimeout)
	defer cancel()
	if err := g.provider.client.destroy(ctx, projectID); err != nil {
		var apiErr *apiError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
			return fmt.Errorf("destroy project %q: %w", projectID, err)
		}
		return nil
	}
	return waitUntilDestroyed(ctx, g.provider.client, projectID, g.provider.cfg.PollInterval)
}

type environment struct {
	group          *environmentsGroup
	projectID      string
	key            string
	host           string
	containerPorts []int
	publishedHost  string
	publishedPorts []int
	cfg            output.EnvironmentConfig
	mu             sync.RWMutex
	active         bool
}

var _ output.Environment = (*environment)(nil)
var _ output.GuestToolRunner = (*environment)(nil)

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

func (e *environment) RunTool(
	ctx context.Context,
	name string,
	args json.RawMessage,
) (output.GuestToolResult, error) {
	e.mu.RLock()
	active := e.active
	e.mu.RUnlock()
	if !active {
		return output.GuestToolResult{}, output.ErrEnvironmentGroupDisconnected
	}
	return e.group.provider.runTool(ctx, e.projectID, e.key, name, args)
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
	return e.group.Disconnect()
}

func (e *environment) setActive(active bool) {
	e.mu.Lock()
	e.active = active
	e.mu.Unlock()
}

func environmentRequestFromConfig(key string, cfg output.EnvironmentConfig) environmentRequest {
	ports := portsFromConfig(cfg)
	mem := int(cfg.Resources.MemoryBytes)
	if mem <= 0 {
		mem = 512 * 1024 * 1024
	}
	cpu := int(cfg.Resources.CPUCores)
	if cpu <= 0 {
		cpu = 1
	}
	command := cfg.Command
	if len(command) == 0 {
		command = []string{"/bin/sh", "-c", "trap : TERM INT; tail -f /dev/null & wait"}
	}
	return environmentRequest{
		Name:       key,
		Image:      cfg.Image,
		Ports:      ports,
		CPU:        cpu,
		Memory:     mem,
		Env:        cfg.Env,
		Command:    command,
		WorkingDir: cfg.WorkingDir,
		Mounts:     mountsFromConfig(cfg),
	}
}

func mountsFromConfig(cfg output.EnvironmentConfig) []mountRequest {
	out := make([]mountRequest, 0, len(cfg.Mounts))
	for _, m := range cfg.Mounts {
		path := strings.TrimSpace(m.Path)
		if path == "" {
			continue
		}
		out = append(out, mountRequest{
			Path:      path,
			Ephemeral: m.Ephemeral,
			ReadOnly:  m.ReadOnly,
		})
	}
	return out
}

func portsFromConfig(cfg output.EnvironmentConfig) []portRequest {
	ports := make([]portRequest, 0, len(cfg.Ports))
	for _, mapping := range cfg.Ports {
		port := int(mapping.EnvironmentPort)
		if port <= 0 {
			port = int(mapping.HostPort)
		}
		if port <= 0 {
			continue
		}
		protocol := strings.ToLower(strings.TrimSpace(mapping.Protocol))
		req := portRequest{Port: port}
		if protocol != "" && protocol != "tcp" {
			req.Protocol = protocol
		}
		ports = append(ports, req)
	}
	if len(ports) == 0 {
		ports = []portRequest{{Port: 8022}}
	}
	return ports
}

func boundedContext(parent context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := parent.Deadline(); ok && time.Until(deadline) <= limit {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, limit)
}

func publishedHostPort(env environmentResponse, containerPort int) (host string, hostPort int, ok bool) {
	host = strings.TrimSpace(env.PublishedHost)
	if host == "" {
		host = publishHostDefault
	}
	containerPorts := env.ContainerPorts
	if len(containerPorts) == 0 {
		containerPorts = env.Ports
	}
	published := env.PublishedPorts
	for i, cp := range containerPorts {
		if cp != containerPort {
			continue
		}
		if i < len(published) && published[i] > 0 {
			return host, published[i], true
		}
	}
	if len(published) == 1 && containerPort > 0 {
		return host, published[0], true
	}
	return "", 0, false
}

const publishHostDefault = "127.0.0.1"

func (e *environment) publishedAddr(containerPort int) (string, bool) {
	host := strings.TrimSpace(e.publishedHost)
	if host == "" {
		host = publishHostDefault
	}
	for i, cp := range e.containerPorts {
		if cp != containerPort {
			continue
		}
		if i < len(e.publishedPorts) && e.publishedPorts[i] > 0 {
			return fmt.Sprintf("%s:%d", host, e.publishedPorts[i]), true
		}
	}
	if len(e.publishedPorts) == 1 && containerPort > 0 {
		return fmt.Sprintf("%s:%d", host, e.publishedPorts[0]), true
	}
	return "", false
}
