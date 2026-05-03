package docker

import (
	"context"
	"fmt"

	"github.com/docker/docker/client"
	"naokiagents/service/core/ports/output"
)

// dial constructs a Docker SDK client honoring DOCKER_HOST and any explicit
// overrides on cfg. Reachability is verified with a Ping; an unreachable
// daemon surfaces as [output.ErrRuntimeUnavailable].
func dial(ctx context.Context, cfg Config) (*client.Client, error) {
	opts := []client.Opt{client.FromEnv}
	if cfg.Host != "" {
		opts = append(opts, client.WithHost(cfg.Host))
	}
	if cfg.APIVersion != "" {
		opts = append(opts, client.WithVersion(cfg.APIVersion))
	} else {
		opts = append(opts, client.WithAPIVersionNegotiation())
	}
	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	if _, err := cli.Ping(ctx); err != nil {
		_ = cli.Close()
		return nil, fmt.Errorf("%w: %v", output.ErrRuntimeUnavailable, err)
	}
	return cli, nil
}
