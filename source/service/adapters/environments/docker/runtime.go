package docker

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/docker/go-connections/nat"
	"naokiagents/service/core/ports/output"
)

// Runtime is a Docker-daemon-backed execution backend for [Provider].
type Runtime struct {
	cli *client.Client
	cfg Config
}

// New returns [output.ErrRuntimeUnavailable] (wrapped) when the daemon is unreachable.
func New(ctx context.Context, cfg Config) (*Runtime, error) {
	cfg = cfg.withDefaults()
	cli, err := dial(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Runtime{cli: cli, cfg: cfg}, nil
}

// Close releases the Docker SDK client.
func (r *Runtime) Close() error {
	if r.cli == nil {
		return nil
	}
	return r.cli.Close()
}

func mergedLabels(globals, perCtr map[string]string) map[string]string {
	out := make(map[string]string, len(globals)+len(perCtr))
	for k, v := range globals {
		out[k] = v
	}
	for k, v := range perCtr {
		out[k] = v
	}
	return out
}

func newContainerID() string {
	var buf [12]byte
	_, _ = rand.Read(buf[:])
	return "naoki-" + hex.EncodeToString(buf[:])
}

// Create pulls the image (if missing) and provisions a container.
func (r *Runtime) Create(ctx context.Context, cfg containerConfig) (string, error) {
	if cfg.Image == "" {
		return "", fmt.Errorf("container image is required: %w", output.ErrImageNotFound)
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return "", err
	}
	if cfg.NetworkMode == output.NetworkBridge && cfg.JobID == "" {
		return "", output.ErrJobIDRequiredForBridge
	}

	pullRef := resolvePullRef(r.cfg.ImageRefHost, r.cfg.ImageRefRepo, cfg.Image)
	if err := r.pullImage(ctx, pullRef); err != nil {
		return "", err
	}

	envSlice := make([]string, 0, len(cfg.Env))
	for k, v := range cfg.Env {
		envSlice = append(envSlice, k+"="+v)
	}

	exposedPorts, portBindings := translatePorts(cfg.Ports, cfg.NetworkMode)

	hostCfg := &container.HostConfig{
		NetworkMode:  dockerNetworkMode(cfg.NetworkMode, r.cfg.NetworkName),
		Mounts:       translateMounts(cfg.Mounts),
		PortBindings: portBindings,
	}
	setResourceLimits(hostCfg, cfg.Resources)

	containerCfg := &container.Config{
		Image:        pullRef,
		Env:          envSlice,
		WorkingDir:   cfg.WorkingDir,
		Labels:       mergedLabels(r.cfg.Labels, cfg.Labels),
		ExposedPorts: exposedPorts,
	}
	if len(cfg.Command) > 0 {
		containerCfg.Entrypoint = strslice.StrSlice(cfg.Command)
		containerCfg.Cmd = nil
	}

	name := newContainerID()
	resp, err := r.cli.ContainerCreate(ctx, containerCfg, hostCfg, nil, nil, name)
	if err != nil {
		return "", translateError(err)
	}
	return resp.ID, nil
}

func translateMounts(in []output.Mount) []mount.Mount {
	out := make([]mount.Mount, 0, len(in))
	for _, m := range in {
		if m.Ephemeral {
			if m.ReadOnly {
				// tmpfs: in-memory, read-only, no host path.
				out = append(out, mount.Mount{
					Type:   mount.TypeTmpfs,
					Target: m.Path,
				})
			} else {
				// Anonymous volume: Docker manages lifecycle; destroyed on Remove.
				out = append(out, mount.Mount{
					Type:   mount.TypeVolume,
					Target: m.Path,
				})
			}
		} else {
			out = append(out, mount.Mount{
				Type:     mount.TypeBind,
				Source:   m.HostPath,
				Target:   m.Path,
				ReadOnly: m.ReadOnly,
			})
		}
	}
	return out
}

func translatePorts(ports []output.PortMapping, mode output.NetworkMode) (nat.PortSet, nat.PortMap) {
	if mode != output.NetworkBridge || len(ports) == 0 {
		return nil, nil
	}
	exposed := nat.PortSet{}
	bindings := nat.PortMap{}
	for _, p := range ports {
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		port, err := nat.NewPort(proto, fmt.Sprintf("%d", p.EnvironmentPort))
		if err != nil {
			continue
		}
		exposed[port] = struct{}{}
		bindings[port] = append(bindings[port], nat.PortBinding{
			HostPort: fmt.Sprintf("%d", p.HostPort),
		})
	}
	return exposed, bindings
}

// Start runs the container's entrypoint. Idempotent on already-running.
func (r *Runtime) Start(ctx context.Context, id string) error {
	if err := r.cli.ContainerStart(ctx, id, container.StartOptions{}); err != nil {
		// Already-running is not an error per the port contract.
		if strings.Contains(strings.ToLower(err.Error()), "already started") {
			return nil
		}
		return translateError(err)
	}
	return nil
}

// Stop sends SIGTERM, waits timeout, then SIGKILL.
func (r *Runtime) Stop(ctx context.Context, id string, timeout time.Duration) error {
	secs := int(timeout.Seconds())
	if err := r.cli.ContainerStop(ctx, id, container.StopOptions{Timeout: &secs}); err != nil {
		// Idempotent on a container that's already gone.
		te := translateError(err)
		if errors.Is(te, output.ErrEnvironmentNotFound) {
			return nil
		}
		return te
	}
	return nil
}

// Remove deletes the container. Idempotent on missing.
func (r *Runtime) Remove(ctx context.Context, id string) error {
	if err := r.cli.ContainerRemove(ctx, id, container.RemoveOptions{Force: true}); err != nil {
		te := translateError(err)
		if errors.Is(te, output.ErrEnvironmentNotFound) {
			return nil
		}
		return te
	}
	return nil
}

// Exec runs cmd inside an already-started container and buffers its output.
func (r *Runtime) Exec(ctx context.Context, id string, cmd []string, workdir string) (output.ExecResult, error) {
	cfg := container.ExecOptions{
		Cmd:          cmd,
		WorkingDir:   workdir,
		AttachStdout: true,
		AttachStderr: true,
	}
	created, err := r.cli.ContainerExecCreate(ctx, id, cfg)
	if err != nil {
		return output.ExecResult{}, translateError(err)
	}
	att, err := r.cli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{})
	if err != nil {
		return output.ExecResult{}, translateError(err)
	}
	defer att.Close()

	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, att.Reader); err != nil && !errors.Is(err, io.EOF) {
		return output.ExecResult{}, err
	}

	insp, err := r.cli.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		return output.ExecResult{}, translateError(err)
	}
	return output.ExecResult{
		ExitCode: insp.ExitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}

// Logs returns readers over stdout/stderr. Both readers buffer the whole
// stream so they outlive Remove.
func (r *Runtime) Logs(ctx context.Context, id string) (io.ReadCloser, io.ReadCloser, error) {
	rc, err := r.cli.ContainerLogs(ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
	})
	if err != nil {
		return nil, nil, translateError(err)
	}
	defer rc.Close()
	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, rc); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, err
	}
	return io.NopCloser(bytes.NewReader(stdout.Bytes())), io.NopCloser(bytes.NewReader(stderr.Bytes())), nil
}

// List returns containers whose labels match every key=value in selector.
func (r *Runtime) List(ctx context.Context, selector map[string]string) ([]containerInfo, error) {
	args := filters.NewArgs()
	for k, v := range selector {
		args.Add("label", k+"="+v)
	}
	ctrs, err := r.cli.ContainerList(ctx, container.ListOptions{All: true, Filters: args})
	if err != nil {
		return nil, translateError(err)
	}
	out := make([]containerInfo, 0, len(ctrs))
	for _, c := range ctrs {
		labels := make(map[string]string, len(c.Labels))
		for k, v := range c.Labels {
			labels[k] = v
		}
		out = append(out, containerInfo{
			ID:        c.ID,
			Labels:    labels,
			CreatedAt: time.Unix(c.Created, 0),
		})
	}
	return out, nil
}
