// Package microvm implements EnvironmentsProvider via the Naoki nknode on bare metal.
package microvm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

// ErrUnsupported marks port operations deferred beyond v0.
var ErrUnsupported = errors.New("operation unsupported by microvm environments provider v0")

// Provider implements environment up/down through the nknode HTTP API.
type Provider struct {
	cfg    Config
	client *client
}

var _ output.EnvironmentsProvider = (*Provider)(nil)
var _ output.EnvironmentExistenceReader = (*Provider)(nil)

// NewProvider constructs a provider with a bounded HTTP client.
func NewProvider(cfg Config) (*Provider, error) {
	resolved, err := cfg.withDefaults()
	if err != nil {
		return nil, err
	}
	return &Provider{
		cfg: resolved,
		client: &client{
			baseURL:          resolved.NodeURL,
			http:             &http.Client{Timeout: resolved.RequestTimeout},
			provisionTimeout: resolved.ProvisionTimeout,
		},
	}, nil
}

func (p *Provider) NewGroup() output.EnvironmentsGroup {
	return newEnvironmentsGroup(p)
}

func (p *Provider) List(
	ctx context.Context,
	labelSelector map[string]string,
) ([]output.ListedEnvironment, error) {
	projectID := strings.TrimSpace(labelSelector["naoki.environment_id"])
	if projectID == "" {
		if strings.TrimSpace(labelSelector["naoki.phase"]) != "" {
			return []output.ListedEnvironment{}, nil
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
			return []output.ListedEnvironment{}, nil
		}
		return nil, fmt.Errorf("list project %q: %w", projectID, err)
	}
	if len(project.Environments) == 0 {
		return []output.ListedEnvironment{}, nil
	}
	return []output.ListedEnvironment{{
		ID:     projectID,
		Labels: labelSelector,
	}}, nil
}

func (p *Provider) Remove(ctx context.Context, id string) error {
	if err := p.client.destroy(ctx, id); err != nil {
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return nil
		}
		return err
	}
	return nil
}

func (p *Provider) ExecContainer(
	ctx context.Context,
	containerID string,
	command []string,
	workdir string,
) (output.ExecResult, error) {
	projectID, environmentName, err := parseContainerRef(containerID)
	if err != nil {
		return output.ExecResult{}, fmt.Errorf("exec container: %w", err)
	}
	if len(command) == 0 {
		return output.ExecResult{}, fmt.Errorf("exec command is required")
	}
	return p.exec(ctx, projectID, environmentName, command, workdir)
}

func (p *Provider) CopyPath(context.Context, string, string, string) error {
	return ErrUnsupported
}

func (p *Provider) ContainerReachableAddr(
	ctx context.Context,
	containerID, jobID string,
	port int,
) (string, error) {
	projectID, environmentName, err := parseContainerRef(containerID)
	if err != nil {
		return "", fmt.Errorf("container reachable address: %w", err)
	}
	if jobID != "" && jobID != projectID {
		return "", fmt.Errorf(
			"container reachable address: job id %q does not match environment id %q",
			jobID,
			projectID,
		)
	}
	if port <= 0 {
		return "", fmt.Errorf("container reachable address: invalid port %d", port)
	}

	project, err := p.client.get(ctx, projectID)
	if err != nil {
		return "", err
	}
	for _, env := range project.Environments {
		if env.Name != environmentName {
			continue
		}
		if host, hostPort, ok := publishedHostPort(env, port); ok {
			return fmt.Sprintf("%s:%d", host, hostPort), nil
		}
		host := strings.TrimSpace(env.Host)
		if host == "" {
			host = strings.Split(env.Endpoint, ":")[0]
		}
		if host == "" {
			break
		}
		return fmt.Sprintf("%s:%d", host, port), nil
	}
	return "", output.ErrEnvironmentNotFound
}

func (p *Provider) PruneOrphanJobNetworks(context.Context) error {
	return nil
}

func (p *Provider) Close() error { return nil }

// EnvironmentExists reports whether the nknode still owns the project group.
func (p *Provider) EnvironmentExists(ctx context.Context, environmentID string) (bool, error) {
	_, err := p.client.get(ctx, environmentID)
	if err != nil {
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	return true, nil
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
	resp, err := p.client.exec(ctx, projectID, environmentName, execRequest{
		Command:        command,
		WorkingDir:     workdir,
		TimeoutSeconds: timeoutSeconds,
	})
	if err != nil {
		return output.ExecResult{}, fmt.Errorf("exec: %w", err)
	}
	if msg := strings.TrimSpace(resp.Error); msg != "" {
		return output.ExecResult{}, fmt.Errorf("exec: %w: %s", output.ErrInfrastructure, msg)
	}
	return output.ExecResult{
		ExitCode: resp.ExitCode,
		Stdout:   resp.Stdout,
		Stderr:   resp.Stderr,
	}, nil
}

func (p *Provider) runTool(
	ctx context.Context,
	projectID string,
	environmentName string,
	name string,
	args json.RawMessage,
) (output.GuestToolResult, error) {
	if name == "" || name == "run" {
		return output.GuestToolResult{}, output.ErrGuestToolUnsupported
	}
	resp, status, err := p.client.tool(ctx, projectID, environmentName, name, args)
	if err != nil {
		return output.GuestToolResult{}, fmt.Errorf("tool %s: %w", name, err)
	}
	if status == http.StatusNotFound {
		return output.GuestToolResult{}, output.ErrGuestToolUnsupported
	}
	return output.GuestToolResult{
		OK:      resp.OK,
		Content: resp.Content,
		Error:   resp.Error,
	}, nil
}

func parseContainerRef(containerID string) (projectID, environmentName string, err error) {
	projectID, environmentName, ok := strings.Cut(containerID, ":")
	if !ok || strings.TrimSpace(projectID) == "" || strings.TrimSpace(environmentName) == "" {
		return "", "", fmt.Errorf("invalid microvm environment id %q", containerID)
	}
	return projectID, environmentName, nil
}
