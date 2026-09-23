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

	"naokiagents/service/core/ports/output/pod"
	ecosystemwire "naokiagents/services/ecosystem"
)

const bootCoalesceWindow = 50 * time.Millisecond

type ecosystem struct {
	provider     *Provider
	mu           sync.Mutex
	envs         map[string]*environment
	id           pod.EcosystemID
	projectID    string
	disconnected bool

	pending    []pendingBoot
	coalescing bool
}

type pendingBoot struct {
	key    string
	cfg    pod.Spec
	result chan bootOutcome
}

type bootOutcome struct {
	env pod.Pod
	err error
}

var _ pod.Ecosystem = (*ecosystem)(nil)

func (g *ecosystem) ID() pod.EcosystemID { return g.id }

func newEcosystem(provider *Provider, id pod.EcosystemID) *ecosystem {
	return &ecosystem{
		provider:  provider,
		id:        id,
		projectID: string(id),
		envs:      make(map[string]*environment),
	}
}

func (g *ecosystem) Boot(
	ctx context.Context,
	key string,
	cfg pod.Spec,
) (pod.Pod, error) {
	if g == nil || g.provider == nil {
		return nil, pod.ErrDriverUnavailable
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("environment key is required")
	}
	if err := cfg.NetMode.Validate(); err != nil {
		return nil, err
	}
	if cfg.NetMode != pod.NetBridge {
		return nil, fmt.Errorf("microvm provider requires bridge network mode")
	}
	ecoID := g.id
	if ecoID == "" {
		ecoID = cfg.EcosystemID
	}
	if ecoID == "" {
		return nil, pod.ErrEcosystemIDRequiredForBridge
	}
	if strings.TrimSpace(cfg.Image) == "" {
		return nil, fmt.Errorf("environment image is required")
	}

	outcome := make(chan bootOutcome, 1)

	g.mu.Lock()
	if g.disconnected {
		g.mu.Unlock()
		return nil, pod.ErrEcosystemDisconnected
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
		g.id = ecoID
		g.projectID = string(ecoID)
	} else if string(ecoID) != g.projectID {
		g.mu.Unlock()
		return nil, fmt.Errorf(
			"pod EcosystemID %q does not match ecosystem %q",
			ecoID,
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

func (g *ecosystem) abortPending(err error) {
	g.mu.Lock()
	pending := g.pending
	g.pending = nil
	g.coalescing = false
	g.mu.Unlock()
	for _, item := range pending {
		item.result <- bootOutcome{err: err}
	}
}

func (g *ecosystem) flushPending(ctx context.Context) {
	g.mu.Lock()
	pending := g.pending
	g.pending = nil
	g.coalescing = false
	projectID := g.projectID
	g.mu.Unlock()

	if len(pending) == 0 {
		return
	}

	requests := make([]ecosystemwire.WireUnitSpec, 0, len(pending))
	for _, item := range pending {
		req := environmentRequestFromConfig(item.key, item.cfg)
		req.Image = resolvePullRef(
			g.provider.cfg.OCIPullRegistryHost,
			g.provider.cfg.OCIPullRepository,
			req.Image,
		)
		requests = append(requests, req)
	}

	created, createErr := g.provider.client.create(ctx, projectID, ecosystemwire.WireProvisionRequest{
		Units:      requests,
		TTLMinutes: g.provider.cfg.TTLMinutes,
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
			item.result <- bootOutcome{err: pod.ErrEcosystemDisconnected}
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

func (g *ecosystem) environmentAlreadyAccepted(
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
	for _, env := range project.Units {
		if env.Name == key {
			return true
		}
	}
	return false
}

func responsesFromCreate(
	ctx context.Context,
	g *ecosystem,
	created ecosystemwire.WireEcosystem,
	keys []string,
	createErr error,
) (map[string]ecosystemwire.WireUnit, error) {
	if createErr == nil && created.Status == "running" {
		found := make(map[string]ecosystemwire.WireUnit, len(keys))
		for _, env := range created.Units {
			if env.Status != "running" {
				reason := strings.TrimSpace(env.Error)
				if reason == "" {
					reason = "environment failed to start"
				}
				return nil, fmt.Errorf(
					"boot environment %q: %w: %s",
					env.Name,
					pod.ErrInfrastructure,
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
		return nil, fmt.Errorf("boot environments: %w: %s", pod.ErrInfrastructure, reason)
	}

	pollCtx, cancel := boundedContext(ctx, g.provider.cfg.ProvisionTimeout)
	defer cancel()
	return g.waitForEnvironments(pollCtx, keys)
}

func (g *ecosystem) waitForEnvironments(
	ctx context.Context,
	keys []string,
) (map[string]ecosystemwire.WireUnit, error) {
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
			return nil, fmt.Errorf("boot environments: %w: %s", pod.ErrInfrastructure, reason)
		}

		found := make(map[string]ecosystemwire.WireUnit, len(want))
		for _, env := range project.Units {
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
					pod.ErrInfrastructure,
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

func (g *ecosystem) Get(key string) (pod.Pod, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	env, ok := g.envs[key]
	if !ok {
		return nil, fmt.Errorf("environment %q not found", key)
	}
	return env, nil
}

func (g *ecosystem) Pods() map[string]pod.Pod {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]pod.Pod, len(g.envs))
	for k, v := range g.envs {
		out[k] = v
	}
	return out
}

func (g *ecosystem) Release(key string) error {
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

func (g *ecosystem) Disconnect() error {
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
	group          *ecosystem
	projectID      string
	key            string
	host           string
	containerPorts []int
	publishedHost  string
	publishedPorts []int
	cfg            pod.Spec
	mu             sync.RWMutex
	active         bool
}

var _ pod.Pod = (*environment)(nil)
var _ pod.Tools = (*environment)(nil)

func (e *environment) Key() string { return e.key }

func (e *environment) Ref() string { return e.projectID + ":" + e.key }

func (e *environment) Spec() pod.Spec { return e.cfg }

func (e *environment) Exec(
	ctx context.Context,
	command []string,
	workdir string,
) (pod.ExecResult, error) {
	e.mu.RLock()
	active := e.active
	e.mu.RUnlock()
	if !active {
		return pod.ExecResult{}, pod.ErrEcosystemDisconnected
	}
	if len(command) == 0 {
		return pod.ExecResult{}, fmt.Errorf("exec command is required")
	}
	return e.group.provider.exec(ctx, e.projectID, e.key, command, workdir)
}

func (e *environment) RunTool(
	ctx context.Context,
	name string,
	args json.RawMessage,
) (pod.ToolResult, error) {
	e.mu.RLock()
	active := e.active
	e.mu.RUnlock()
	if !active {
		return pod.ToolResult{}, pod.ErrEcosystemDisconnected
	}
	return e.group.provider.runTool(ctx, e.projectID, e.key, name, args)
}

func (e *environment) Status() pod.Status {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.active {
		return pod.StatusActive
	}
	return pod.StatusDisconnected
}

func (e *environment) Disconnect() error {
	return e.group.Disconnect()
}

func (e *environment) setActive(active bool) {
	e.mu.Lock()
	e.active = active
	e.mu.Unlock()
}

func environmentRequestFromConfig(key string, cfg pod.Spec) ecosystemwire.WireUnitSpec {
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
	return ecosystemwire.WireUnitSpec{
		Name:       key,
		Image:      cfg.Image,
		Ports:      ports,
		CPU:        cpu,
		Memory:     mem,
		Env:        cfg.Variables,
		Command:    command,
		WorkingDir: cfg.WorkingDir,
		Mounts:     mountsFromConfig(cfg),
	}
}

func mountsFromConfig(cfg pod.Spec) []ecosystemwire.WireMount {
	out := make([]ecosystemwire.WireMount, 0, len(cfg.Mounts))
	for _, m := range cfg.Mounts {
		path := strings.TrimSpace(m.Path)
		if path == "" {
			continue
		}
		out = append(out, ecosystemwire.WireMount{
			Path:      path,
			Ephemeral: m.Ephemeral,
			ReadOnly:  m.ReadOnly,
		})
	}
	return out
}

func portsFromConfig(cfg pod.Spec) []ecosystemwire.WirePort {
	ports := make([]ecosystemwire.WirePort, 0, len(cfg.Ports))
	for _, mapping := range cfg.Ports {
		port := int(mapping.PodPort)
		if port <= 0 {
			port = int(mapping.HostPort)
		}
		if port <= 0 {
			continue
		}
		protocol := strings.ToLower(strings.TrimSpace(mapping.Protocol))
		req := ecosystemwire.WirePort{Port: port}
		if protocol != "" && protocol != "tcp" {
			req.Protocol = protocol
		}
		ports = append(ports, req)
	}
	if len(ports) == 0 {
		ports = []ecosystemwire.WirePort{{Port: 8022}}
	}
	return ports
}

func boundedContext(parent context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := parent.Deadline(); ok && time.Until(deadline) <= limit {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, limit)
}

func publishedHostPort(env ecosystemwire.WireUnit, containerPort int) (host string, hostPort int, ok bool) {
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
