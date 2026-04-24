package kata

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/snapshots"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"
	"github.com/oklog/ulid/v2"
	"naokiagents/service/core/ports/output"
)

const (
	labelNetworkMode = "naoki.network.mode"

	// snapshotDiskQuotaLabel is a best-effort hint for snapshotters that support
	// writable-layer quotas; standard overlayfs may ignore it (see checkpoint notes).
	snapshotDiskQuotaLabel = "containerd.io/snapshot/disk-quota-bytes"
)

// Runtime is a Kata-backed output.ContainerRuntime using containerd.
type Runtime struct {
	cli      *containerd.Client
	cfg      Config
	networks *jobNetworks // per-job CNI partitioning (plan 05)
}

var _ output.ContainerRuntime = (*Runtime)(nil)

// New connects to containerd and returns a runtime. cfg is defaulted and LogsDir
// is created on disk.
func New(ctx context.Context, cfg Config) (*Runtime, error) {
	if err := requireCgroupsV2(); err != nil {
		return nil, err
	}
	cfg = cfg.withDefaults()
	if err := os.MkdirAll(cfg.LogsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}
	cli, _, err := dial(ctx, cfg)
	if err != nil {
		return nil, err
	}
	poolCIDR, err := parsePoolFromEnv()
	if err != nil {
		return nil, err
	}
	// Persist subnet assignments alongside the logs dir — the adapter
	// already owns that directory's lifecycle and it is safe to write to.
	poolPath := filepath.Join(filepath.Dir(cfg.LogsDir), "net-pool.json")
	pool := loadSubnetPool(poolCIDR, jobSubnetSize, poolPath)
	return &Runtime{cli: cli, cfg: cfg, networks: newJobNetworks(pool)}, nil
}

// Close releases the containerd client.
func (r *Runtime) Close() error {
	if r.cli == nil {
		return nil
	}
	return r.cli.Close()
}

func mergeRuntimeLabels(cfg output.ContainerConfig) map[string]string {
	labels := make(map[string]string, len(cfg.Labels)+1)
	for k, v := range cfg.Labels {
		labels[k] = v
	}
	labels[labelNetworkMode] = string(cfg.NetworkMode)
	return labels
}

// Create pulls the image and provisions the container (not started).
func (r *Runtime) Create(ctx context.Context, cfg output.ContainerConfig) (string, error) {
	if cfg.Image == "" {
		return "", fmt.Errorf("container image is required: %w", output.ErrImageNotFound)
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return "", err
	}
	if cfg.NetworkMode == output.NetworkBridge && cfg.JobID == "" {
		return "", output.ErrJobIDRequiredForBridge
	}

	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)

	img, err := r.pullImage(ctx, cfg.Image)
	if err != nil {
		return "", err
	}

	id := newContainerID()

	var snapOpts []snapshots.Opt
	if cfg.Resources.DiskSizeBytes > 0 {
		snapOpts = append(snapOpts, snapshots.WithLabels(map[string]string{
			snapshotDiskQuotaLabel: strconv.FormatUint(cfg.Resources.DiskSizeBytes, 10),
		}))
	}

	newOpts := []containerd.NewContainerOpts{
		containerd.WithImage(img),
		containerd.WithRuntime(r.cfg.RuntimeName, nil),
		containerd.WithSnapshotter(r.cfg.Snapshotter),
		containerd.WithNewSnapshot(id+"-snap", img, snapOpts...),
		containerd.WithImageConfigLabels(img),
		containerd.WithAdditionalContainerLabels(mergeRuntimeLabels(cfg)),
		containerd.WithNewSpec(specOpts(cfg, img, r.cfg.TargetPlatform)...),
	}
	if cfg.NetworkMode == output.NetworkBridge {
		// JobID persisted in the extension so teardown (possibly after an
		// adapter restart) knows which per-job network to tear down.
		newOpts = append(newOpts, containerd.WithContainerExtension(ctrCniMetadataExtension, &ctrNetworkMetaData{EnableCni: true, JobID: cfg.JobID}))
	}

	_, err = r.cli.NewContainer(ctx, id, newOpts...)
	if err != nil {
		return "", wrapContainerdErr(err)
	}
	return id, nil
}

// Start runs the container entrypoint. Idempotent for an already-running task.
func (r *Runtime) Start(ctx context.Context, id string) error {
	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)
	c, err := r.cli.LoadContainer(ctx, id)
	if err != nil {
		return wrapContainerdErr(err)
	}

	task, err := c.Task(ctx, nil)
	if err == nil {
		st, stErr := task.Status(ctx)
		if stErr != nil {
			return wrapContainerdErr(stErr)
		}
		switch st.Status {
		case containerd.Running:
			return nil
		case containerd.Stopped:
			return fmt.Errorf("container %s has stopped; create a new container to run again", id)
		case containerd.Created:
			return r.finishStart(ctx, c, task)
		default:
			return nil
		}
	}
	if !errdefs.IsNotFound(err) {
		return wrapContainerdErr(err)
	}

	creator, ioErr := r.taskIOCreator(c.ID())
	if ioErr != nil {
		return fmt.Errorf("task io: %w", ioErr)
	}
	task, err = c.NewTask(ctx, creator)
	if err != nil {
		return wrapContainerdErr(err)
	}
	return r.finishStart(ctx, c, task)
}

func (r *Runtime) finishStart(ctx context.Context, c containerd.Container, task containerd.Task) error {
	labels, err := c.Labels(ctx)
	if err != nil {
		return wrapContainerdErr(err)
	}
	if labels[labelNetworkMode] == string(output.NetworkBridge) {
		jobID, err := cniJobIDFromContainer(ctx, c)
		if err != nil {
			_, _ = task.Delete(ctx, containerd.WithProcessKill)
			return err
		}
		if err := r.setupCNIBridge(ctx, c, task, jobID); err != nil {
			_, _ = task.Delete(ctx, containerd.WithProcessKill)
			return err
		}
	}
	if err := task.Start(ctx); err != nil {
		return wrapContainerdErr(err)
	}
	return nil
}

// Stop sends SIGTERM, waits, then SIGKILL. Idempotent when the task is gone or stopped.
func (r *Runtime) Stop(ctx context.Context, id string, timeout time.Duration) error {
	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)
	c, err := r.cli.LoadContainer(ctx, id)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return wrapContainerdErr(err)
	}

	task, err := c.Task(ctx, nil)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return wrapContainerdErr(err)
	}

	st, err := task.Status(ctx)
	if err != nil {
		return wrapContainerdErr(err)
	}
	switch st.Status {
	case containerd.Stopped:
		return nil
	case containerd.Created:
		_, delErr := task.Delete(ctx, containerd.WithProcessKill)
		if delErr != nil && !errdefs.IsNotFound(delErr) {
			return wrapContainerdErr(delErr)
		}
		return nil
	case containerd.Running:
		// continue
	default:
		return nil
	}

	if err := task.Kill(ctx, syscall.SIGTERM, containerd.WithKillAll); err != nil && !errdefs.IsNotFound(err) && !errdefs.IsFailedPrecondition(err) {
		return wrapContainerdErr(err)
	}

	statusCh, err := task.Wait(ctx)
	if err != nil {
		return wrapContainerdErr(err)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-statusCh:
		return nil
	case <-timer.C:
	}

	if err := task.Kill(ctx, syscall.SIGKILL, containerd.WithKillAll); err != nil && !errdefs.IsNotFound(err) && !errdefs.IsFailedPrecondition(err) {
		return wrapContainerdErr(err)
	}
	<-statusCh
	return nil
}

// Remove deletes the container and rootfs snapshot. Idempotent when the container is already gone.
func (r *Runtime) Remove(ctx context.Context, id string) error {
	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)
	c, err := r.cli.LoadContainer(ctx, id)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return wrapContainerdErr(err)
	}

	// Capture the JobID before we delete the container — the extension
	// disappears with the container row.
	jobID, _ := cniJobIDFromContainer(ctx, c)

	// CNI teardown is best-effort: a missing CNI plugin binary, or a
	// netns that already vanished, must not prevent us from deleting
	// the container. Otherwise a single broken plugin pins every
	// container that ever used it (the reaper retries forever and the
	// containerd state grows unbounded).
	cniErr := r.removeCNIIfEnabled(ctx, c)

	if task, err := c.Task(ctx, nil); err == nil {
		if _, delErr := task.Delete(ctx, containerd.WithProcessKill); delErr != nil && !errdefs.IsNotFound(delErr) {
			return wrapContainerdErr(delErr)
		}
	} else if !errdefs.IsNotFound(err) {
		return wrapContainerdErr(err)
	}

	if err := c.Delete(ctx, containerd.WithSnapshotCleanup); err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return wrapContainerdErr(err)
	}

	// CNI failure is intentionally swallowed: the container is gone,
	// the reaper's job is done, and the netns will be reaped by the
	// kernel when the last process exits. Silencing this here also
	// stops the reaper from skipping its workspace-cleanup step on a
	// non-fatal error and from re-logging the same plugin issue every
	// 60 seconds. _ = cniErr keeps `go vet` quiet without losing the
	// chain to grep for if we ever need to revisit.
	_ = cniErr

	// Orphan-teardown: if this was the last container in jobID's network,
	// drop the gocni client + release the subnet. Failures here only leak
	// pool state — they must not fail Remove itself.
	if jobID != "" && r.networks != nil {
		if err := r.removeJobNetworkIfOrphan(ctx, jobID); err != nil {
			// Best-effort: log via fmt.Errorf returned up for tests; the
			// kata adapter has no logger. Consumers see this as the caller
			// context via wrapContainerdErr on earlier lines only.
			_ = err
		}
	}
	return nil
}

// removeJobNetworkIfOrphan checks whether any containers still carry the
// given naoki.job_id label. If none remain, evicts the gocni client and
// releases the subnet back to the pool. The Linux bridge link is cleaned
// up by the CNI plugins when the last attached netns goes away — we do
// not call `ip link del` directly.
func (r *Runtime) removeJobNetworkIfOrphan(ctx context.Context, jobID string) error {
	survivors, err := r.List(ctx, map[string]string{"naoki.job_id": jobID})
	if err != nil {
		return fmt.Errorf("list survivors: %w", err)
	}
	if len(survivors) > 0 {
		return nil
	}
	r.networks.drop(jobID)
	return nil
}

// List returns metadata for every container in this adapter's namespace
// whose labels contain every key=value pair in selector. An empty selector
// matches all containers.
//
// This is the backstop cleanup path (plan 04 § Step 4). The authoritative
// per-job cleanup remains [Runtime.Remove] called from the worker's defer.
func (r *Runtime) List(ctx context.Context, selector map[string]string) ([]output.ContainerInfo, error) {
	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)

	// containerd supports server-side label filtering via "labels.<key>==<value>"
	// — building them saves us from filtering client-side on busy hosts.
	var filters []string
	for k, v := range selector {
		filters = append(filters, fmt.Sprintf("labels.%q==%q", k, v))
	}
	cs, err := r.cli.Containers(ctx, filters...)
	if err != nil {
		return nil, wrapContainerdErr(err)
	}
	out := make([]output.ContainerInfo, 0, len(cs))
	for _, c := range cs {
		info, err := c.Info(ctx)
		if err != nil {
			if errdefs.IsNotFound(err) {
				continue
			}
			return nil, wrapContainerdErr(err)
		}
		labels := make(map[string]string, len(info.Labels))
		for k, v := range info.Labels {
			labels[k] = v
		}
		out = append(out, output.ContainerInfo{
			ID:        info.ID,
			Labels:    labels,
			CreatedAt: info.CreatedAt,
		})
	}
	return out, nil
}

func newContainerID() string {
	entropy := ulid.Monotonic(rand.Reader, 0)
	return ulid.MustNew(ulid.Timestamp(time.Now()), entropy).String()
}
