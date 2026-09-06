// Package awslambda implements the up/down subset of PodDriver
// through the naoki-platform Python provisioner HTTP contract.
package awslambda

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"naokiagents/service/core/ports/output/pod"
)

// ErrUnsupported marks port operations intentionally deferred beyond v0.
var ErrUnsupported = errors.New("operation unsupported by aws-lambda environments provider v0")

// Provider implements environment up/down through the provisioner.
type Provider struct {
	cfg    Config
	client *client
}

var _ pod.Driver = (*Provider)(nil)
var _ pod.ExistenceReader = (*Provider)(nil)

// NewProvider constructs a provider with a bounded HTTP client.
func NewProvider(cfg Config) (*Provider, error) {
	resolved, err := cfg.withDefaults()
	if err != nil {
		return nil, err
	}
	return newWithHTTPClient(
		resolved,
		&http.Client{Timeout: resolved.RequestTimeout},
	), nil
}

func newWithHTTPClient(cfg Config, httpClient *http.Client) *Provider {
	return &Provider{
		cfg: cfg,
		client: &client{
			baseURL:          cfg.BaseURL,
			executionBaseURL: cfg.ExecutionBaseURL,
			apiKey:           cfg.APIKey,
			http:             httpClient,
		},
	}
}

func (p *Provider) NewEcosystem(id pod.EcosystemID) pod.Ecosystem {
	return newEcosystem(p, id)
}

func (p *Provider) List(
	ctx context.Context,
	labelSelector map[string]string,
) ([]pod.Listed, error) {
	projectID := strings.TrimSpace(labelSelector["naoki.environment_id"])
	if projectID == "" {
		// The shared reaper lists Docker environments by naoki.phase. The
		// provisioner API deliberately exposes project-scoped GETs only, so
		// cloud-wide orphan cleanup belongs to naoki-platform's TTL sweeper.
		if strings.TrimSpace(labelSelector["naoki.phase"]) != "" {
			return []pod.Listed{}, nil
		}
		return nil, fmt.Errorf(
			"list: naoki.environment_id selector is required: %w",
			ErrUnsupported,
		)
	}
	project, err := p.client.get(ctx, projectID)
	if err != nil {
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return []pod.Listed{}, nil
		}
		return nil, fmt.Errorf("list project %q: %w", projectID, err)
	}
	rows := make([]pod.Listed, 0, len(project.Environments))
	for _, environment := range project.Environments {
		if environment.Status != "running" {
			continue
		}
		rows = append(rows, pod.Listed{
			ID: projectID + ":" + environment.Name,
			Labels: map[string]string{
				"naoki.environment_id": projectID,
			},
		})
	}
	return rows, nil
}

// EnvironmentExists checks the provisioner control plane only. It deliberately does
// not dial the preview task or any application route: a workload may legitimately
// serve /api while returning 404 on /.
func (p *Provider) Exists(ctx context.Context, environmentID string) (bool, error) {
	environmentID = strings.TrimSpace(environmentID)
	if environmentID == "" {
		return false, fmt.Errorf("environment exists: environment id is required")
	}
	_, err := p.client.get(ctx, environmentID)
	if err == nil {
		return true, nil
	}
	var apiErr *apiError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("environment exists %q: %w", environmentID, err)
}

func (p *Provider) Remove(ctx context.Context, environmentID string) error {
	environmentID = strings.TrimSpace(environmentID)
	if environmentID == "" {
		return fmt.Errorf("remove environment: environment id is required")
	}
	projectID, _, hasEnvironmentName := strings.Cut(environmentID, ":")
	if hasEnvironmentName {
		environmentID = projectID
	}
	if err := p.client.destroy(ctx, environmentID); err != nil {
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return nil
		}
		return fmt.Errorf("remove environment %q: %w", environmentID, err)
	}

	pollCtx, cancel := boundedContext(ctx, p.cfg.DeleteTimeout)
	defer cancel()
	err := waitUntilDestroyed(pollCtx, p.client, environmentID, p.cfg.PollInterval)
	// DELETE was accepted, so the teardown is committed even if confirmation
	// outran DeleteTimeout. Reporting it as an error left the environment row
	// RUNNING while AWS was already gone, and nothing reconciled it back.
	// A cancelled caller context still propagates: we cannot finish the work.
	if errors.Is(err, ErrDestroyPending) && ctx.Err() == nil {
		slog.Warn("aws-lambda: destroy accepted but not confirmed in time",
			"project_id", environmentID,
			"delete_timeout", p.cfg.DeleteTimeout,
		)
		return nil
	}
	return err
}

func (p *Provider) Exec(
	ctx context.Context,
	containerID string,
	command []string,
	workdir string,
) (pod.ExecResult, error) {
	projectID, environmentName, ok := strings.Cut(containerID, ":")
	if !ok || strings.TrimSpace(projectID) == "" ||
		strings.TrimSpace(environmentName) == "" {
		return pod.ExecResult{}, fmt.Errorf(
			"exec container: invalid aws-lambda environment id %q",
			containerID,
		)
	}
	if len(command) == 0 {
		return pod.ExecResult{}, fmt.Errorf("exec command is required")
	}
	return p.exec(ctx, projectID, environmentName, command, workdir)
}

func (p *Provider) ReachableAddr(
	_ context.Context,
	runtimeID string,
	_ pod.EcosystemID,
	port int,
) (string, error) {
	projectID, environmentName, ok := strings.Cut(runtimeID, ":")
	if !ok || strings.TrimSpace(projectID) == "" ||
		strings.TrimSpace(environmentName) == "" {
		return "", fmt.Errorf(
			"container reachable address: invalid aws-lambda environment id %q",
			runtimeID,
		)
	}
	if port <= 0 {
		return "", fmt.Errorf("container reachable address: invalid port %d", port)
	}
	// Provisioner registers Cloud Map as {envName}.{projectId}.internal.
	// Derive it here — do NOT GET the provisioner on the proxy hot path.
	// Browsers fan out dozens of asset requests; each GET would hit API
	// Gateway/Lambda and throttle into "upstream resolve failed" 502s.
	host := environmentName + "." + projectID + ".internal"
	return fmt.Sprintf("%s:%d", host, port), nil
}

func (*Provider) CopyPath(context.Context, string, string, string) error {
	return fmt.Errorf("copy path: %w", ErrUnsupported)
}

func (*Provider) PruneOrphanNets(context.Context) error {
	// Per-job bridge networks are specific to the Docker provider. AWS
	// networking is removed with the project or by naoki-platform's TTL sweep.
	return nil
}

func (*Provider) Close() error {
	return nil
}
