package docker

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/strslice"
	dockererr "github.com/docker/docker/errdefs"
	"naokiagents/service/core/ports/output"
)

func jobNetworkName(jobID string) string {
	return "njob-" + jobID
}

func jobContainerName(jobID, key string) string {
	return "njob-" + jobID + "-" + key
}

func (r *Runtime) ensureJobNetwork(ctx context.Context, jobID string) (string, error) {
	name := jobNetworkName(jobID)
	if _, err := r.cli.NetworkInspect(ctx, name, network.InspectOptions{}); err == nil {
		return name, nil
	} else if !dockererr.IsNotFound(err) {
		return "", translateError(err)
	}
	_, err := r.cli.NetworkCreate(ctx, name, network.CreateOptions{})
	if err == nil {
		return name, nil
	}
	if dockererr.IsConflict(err) {
		return name, nil
	}
	return "", translateError(err)
}

func (r *Runtime) removeJobNetwork(ctx context.Context, jobID string) error {
	err := r.cli.NetworkRemove(ctx, jobNetworkName(jobID))
	if dockererr.IsNotFound(err) {
		return nil
	}
	return translateError(err)
}

// PruneOrphanJobNetworks removes njob-* networks with no attached containers.
func (r *Runtime) PruneOrphanJobNetworks(ctx context.Context) error {
	nets, err := r.cli.NetworkList(ctx, network.ListOptions{
		Filters: filters.NewArgs(filters.Arg("name", "njob-")),
	})
	if err != nil {
		return translateError(err)
	}
	var failed int
	for _, n := range nets {
		// NetworkList often omits Containers; inspect before attempting remove.
		inspected, err := r.cli.NetworkInspect(ctx, n.ID, network.InspectOptions{})
		if err != nil {
			if dockererr.IsNotFound(err) {
				continue
			}
			failed++
			slog.Warn("orphan job network inspect failed",
				"network_id", n.ID, "network_name", n.Name, "err", err)
			continue
		}
		if len(inspected.Containers) > 0 {
			continue
		}
		if err := r.cli.NetworkRemove(ctx, n.ID); err != nil {
			if dockererr.IsNotFound(err) {
				continue
			}
			// Still attached (race) — not an orphan; skip without failing the sweep.
			if strings.Contains(err.Error(), "has active endpoints") {
				continue
			}
			failed++
			slog.Warn("orphan job network remove failed",
				"network_id", n.ID, "network_name", n.Name, "err", err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("failed to remove %d orphan job network(s)", failed)
	}
	return nil
}

// createSessionContainer provisions a container for [EnvironmentsGroup.Boot].
// serviceKey is the network alias (D-06) when networkName is set.
func (r *Runtime) createSessionContainer(ctx context.Context, cfg containerConfig, networkName, containerName, serviceKey string) (string, error) {
	if cfg.Image == "" {
		return "", fmt.Errorf("container image is required: %w", output.ErrImageNotFound)
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return "", err
	}
	if cfg.NetworkMode == output.NetworkBridge && cfg.JobID == "" {
		return "", output.ErrJobIDRequiredForBridge
	}
	if err := r.pullImage(ctx, cfg.Image); err != nil {
		return "", err
	}

	envSlice := make([]string, 0, len(cfg.Env))
	for k, v := range cfg.Env {
		envSlice = append(envSlice, k+"="+v)
	}

	exposedPorts, portBindings := translatePorts(cfg.Ports, cfg.NetworkMode)

	hostCfg := &container.HostConfig{
		Mounts:       translateMounts(cfg.Mounts),
		PortBindings: portBindings,
	}
	setResourceLimits(hostCfg, cfg.Resources)
	switch cfg.NetworkMode {
	case output.NetworkNone:
		hostCfg.NetworkMode = container.NetworkMode("none")
	case output.NetworkHost:
		hostCfg.NetworkMode = container.NetworkMode("host")
	case output.NetworkBridge:
		if networkName != "" {
			hostCfg.NetworkMode = container.NetworkMode(networkName)
		} else {
			hostCfg.NetworkMode = dockerNetworkMode(cfg.NetworkMode, r.cfg.NetworkName)
		}
	}

	containerCfg := &container.Config{
		Image:        cfg.Image,
		Env:          envSlice,
		WorkingDir:   cfg.WorkingDir,
		Labels:       mergedLabels(r.cfg.Labels, cfg.Labels),
		ExposedPorts: exposedPorts,
	}
	if len(cfg.Command) > 0 {
		containerCfg.Entrypoint = strslice.StrSlice(cfg.Command)
	}

	name := containerName
	if name == "" {
		name = newContainerID()
	}
	var netCfg *network.NetworkingConfig
	if networkName != "" && strings.TrimSpace(serviceKey) != "" {
		netCfg = &network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{
				networkName: {Aliases: []string{serviceKey}},
			},
		}
	}
	resp, err := r.cli.ContainerCreate(ctx, containerCfg, hostCfg, netCfg, nil, name)
	if err != nil {
		return "", translateError(err)
	}
	return resp.ID, nil
}
