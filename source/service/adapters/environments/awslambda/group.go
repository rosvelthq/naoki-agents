package awslambda

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

// bootCoalesceWindow lets concurrent Boot callers (e.g. ticket execution fanout)
// join one POST so the provisioner can RunTask in parallel.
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
	cfg.JobID = strings.TrimSpace(cfg.JobID)
	if cfg.JobID != "" {
		key = sanitizeEnvironmentName(cfg.JobID, key)
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return nil, err
	}
	if cfg.NetworkMode != output.NetworkBridge {
		return nil, fmt.Errorf("aws-lambda provider requires bridge network mode")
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
		requests = append(requests, environmentRequestFromConfig(
			item.key,
			item.cfg,
			g.provider.cfg.DefaultPort,
		))
	}

	createErr := g.provider.client.create(ctx, projectID, createRequest{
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

	pollCtx, cancel := boundedContext(ctx, g.provider.cfg.ProvisionTimeout)
	defer cancel()

	responses, waitErr := g.waitForEnvironments(pollCtx, keysOf(pending))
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
				"boot environment %q: missing from provisioner response",
				item.key,
			)}
			continue
		}
		env := &environment{
			group:     g,
			projectID: projectID,
			key:       item.key,
			endpoint:  response.Endpoint,
			host:      response.Host,
			ports:     append([]int(nil), response.Ports...),
			cfg:       item.cfg,
			active:    true,
		}
		if env.endpoint == "" && env.host != "" && len(env.ports) > 0 {
			env.endpoint = fmt.Sprintf("%s:%d", env.host, env.ports[0])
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
			return nil, fmt.Errorf(
				"boot environments: %w: %s",
				output.ErrInfrastructure,
				project.Error,
			)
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
				return nil, fmt.Errorf(
					"boot environment %q: %w: %s",
					env.Name,
					output.ErrInfrastructure,
					env.Error,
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
	result := make(map[string]output.Environment, len(g.envs))
	for key, env := range g.envs {
		result[key] = env
	}
	return result
}

func (g *environmentsGroup) Release(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("environment key is required")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disconnected {
		return output.ErrEnvironmentGroupDisconnected
	}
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
	g.disconnected = true
	projectID := g.projectID
	g.projectID = ""
	envs := make([]*environment, 0, len(g.envs))
	for _, env := range g.envs {
		envs = append(envs, env)
	}
	g.envs = make(map[string]*environment)
	g.mu.Unlock()

	for _, env := range envs {
		env.setActive(false)
	}
	if projectID == "" {
		return nil
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		g.provider.cfg.DeleteTimeout,
	)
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
	group     *environmentsGroup
	projectID string
	key       string
	endpoint  string
	host      string
	ports     []int
	cfg       output.EnvironmentConfig
	mu        sync.RWMutex
	active    bool
}

var _ output.Environment = (*environment)(nil)

func (e *environment) Name() string {
	return e.projectID + ":" + e.key
}

func (e *environment) Config() output.EnvironmentConfig {
	return e.cfg
}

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

func (p *Provider) exec(
	ctx context.Context,
	projectID string,
	environmentName string,
	command []string,
	workdir string,
) (output.ExecResult, error) {
	timeoutSeconds := 120
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return output.ExecResult{}, context.DeadlineExceeded
		}
		timeoutSeconds = int(math.Ceil(remaining.Seconds()))
		if timeoutSeconds > 900 {
			timeoutSeconds = 900
		}
	}
	execution, err := p.client.submitExecution(
		ctx,
		projectID,
		environmentName,
		executionRequest{
			Command:        command,
			WorkingDir:     workdir,
			TimeoutSeconds: timeoutSeconds,
		},
	)
	if err != nil {
		return output.ExecResult{}, fmt.Errorf("submit exec: %w", err)
	}
	if strings.TrimSpace(execution.ExecutionID) == "" {
		return output.ExecResult{}, fmt.Errorf(
			"submit exec: %w: response missing execution id",
			output.ErrInfrastructure,
		)
	}

	ticker := time.NewTicker(p.cfg.PollInterval)
	defer ticker.Stop()
	for {
		execution, err = p.client.getExecution(
			ctx,
			projectID,
			environmentName,
			execution.ExecutionID,
		)
		if err != nil {
			return output.ExecResult{}, fmt.Errorf("poll exec: %w", err)
		}
		switch execution.Status {
		case "succeeded":
			return output.ExecResult{
				ExitCode: execution.ExitCode,
				Stdout:   execution.Stdout,
				Stderr:   execution.Stderr,
			}, nil
		case "failed":
			reason := strings.TrimSpace(execution.Error)
			if reason == "" {
				reason = "execution broker failed"
			}
			if execution.TimedOut {
				return output.ExecResult{}, fmt.Errorf(
					"exec: %w: %s",
					context.DeadlineExceeded,
					reason,
				)
			}
			return output.ExecResult{}, fmt.Errorf(
				"exec: %w: %s",
				output.ErrInfrastructure,
				reason,
			)
		case "cancelled":
			return output.ExecResult{}, context.Canceled
		}

		select {
		case <-ctx.Done():
			p.client.cancelExecution(
				projectID,
				environmentName,
				execution.ExecutionID,
			)
			return output.ExecResult{}, ctx.Err()
		case <-ticker.C:
		}
	}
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

func environmentRequestFromConfig(
	key string,
	cfg output.EnvironmentConfig,
	fallbackPort int,
) environmentRequest {
	ports := portsFromConfig(cfg, fallbackPort)
	cpu, memory := fargateResources(cfg.Resources)
	command := cfg.Command
	if len(command) == 0 {
		// Keep-alive until Exec post-ready owns the process (Unix debt; see
		// prod-env-providing guide). Platform does not invent a command.
		command = []string{
			"/bin/sh",
			"-c",
			"trap : TERM INT; tail -f /dev/null & wait",
		}
	}
	return environmentRequest{
		Name:       key,
		Image:      provisionerImage(cfg.Image),
		Ports:      ports,
		CPU:        cpu,
		Memory:     memory,
		Env:        cfg.Env,
		Command:    command,
		WorkingDir: cfg.WorkingDir,
	}
}

func portsFromConfig(cfg output.EnvironmentConfig, fallbackPort int) []portRequest {
	ports := make([]portRequest, 0, len(cfg.Ports))
	for _, mapping := range cfg.Ports {
		if mapping.EnvironmentPort <= 0 {
			continue
		}
		protocol := strings.ToLower(strings.TrimSpace(mapping.Protocol))
		req := portRequest{Port: int(mapping.EnvironmentPort)}
		if protocol != "" && protocol != "tcp" {
			req.Protocol = protocol
		}
		ports = append(ports, req)
	}
	if len(ports) == 0 {
		ports = []portRequest{{Port: fallbackPort}}
	}
	return ports
}

func provisionerImage(image string) string {
	image = strings.TrimSpace(image)
	// Product smoke refs use hash@orgid; the shared ECR repository uses a
	// single DNS/tag-safe token for the same identity.
	if strings.Contains(image, "@") && !strings.Contains(image, "@sha256:") &&
		!strings.Contains(image, "/") {
		return strings.NewReplacer("@", "-", ":", "-").Replace(image)
	}
	return image
}

func fargateResources(limits output.ResourceLimits) (int, int) {
	cpu := 1024
	if limits.CPUCores > 0 {
		requested := int(math.Ceil(limits.CPUCores * 1024))
		cpu = 16384
		for _, candidate := range []int{256, 512, 1024, 2048, 4096, 8192, 16384} {
			if requested <= candidate {
				cpu = candidate
				break
			}
		}
	}

	requestedMemory := 0
	if limits.MemoryBytes > 0 {
		requestedMemory = int(math.Ceil(float64(limits.MemoryBytes) / (1024 * 1024)))
	}
	minimums := map[int]int{
		256: 512, 512: 1024, 1024: 2048, 2048: 4096,
		4096: 8192, 8192: 16384, 16384: 32768,
	}
	steps := map[int]int{
		256: 512, 512: 1024, 1024: 1024, 2048: 1024,
		4096: 1024, 8192: 4096, 16384: 8192,
	}
	memory := max(requestedMemory, minimums[cpu])
	step := steps[cpu]
	memory = ((memory + step - 1) / step) * step
	return cpu, memory
}

func boundedContext(parent context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := parent.Deadline(); ok && time.Until(deadline) <= limit {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, limit)
}
