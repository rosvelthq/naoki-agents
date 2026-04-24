package kata

import (
	"context"
	"fmt"
	"sync"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	gocni "github.com/containerd/go-cni"
	"github.com/containerd/typeurl/v2"
	"naokiagents/service/core/ports/output"
)

// Extension key and payload mirror github.com/containerd/containerd/v2/cmd/ctr/commands
// so CNI teardown matches ctr's metadata.
const ctrCniMetadataExtension = "ctr.cni-containerd.metadata"

type ctrNetworkMetaData struct {
	EnableCni bool
	// JobID carries the per-job network scoping (plan 05). Older
	// containers may be missing this — teardown falls back to the
	// default conf list in that case, so upgrades do not orphan bridges.
	JobID string
}

func init() {
	typeurl.Register(&ctrNetworkMetaData{}, "github.com/containerd/containerd/v2/cmd/ctr/commands", "NetworkMetaData")
}

// cniJobIDFromContainer reads the JobID embedded in the container's CNI
// metadata extension. Returns an empty string (no error) if the container
// predates plan 05 — older rows have the extension but no JobID field.
func cniJobIDFromContainer(ctx context.Context, c containerd.Container) (string, error) {
	exts, err := c.Extensions(ctx)
	if err != nil {
		return "", err
	}
	raw, ok := exts[ctrCniMetadataExtension]
	if !ok {
		return "", nil
	}
	v, err := typeurl.UnmarshalAny(raw)
	if err != nil {
		return "", err
	}
	meta, ok := v.(*ctrNetworkMetaData)
	if !ok {
		return "", nil
	}
	return meta.JobID, nil
}

func cniFullID(ctx context.Context, containerID string) string {
	ns, ok := namespaces.Namespace(ctx)
	if !ok || ns == "" {
		return containerID
	}
	return fmt.Sprintf("%s-%s", ns, containerID)
}

// jobNetworks is the per-job CNI manager. It lazily builds a gocni client
// for each job the first time a container in that job is created, caches
// it, and hands the same instance back on subsequent containers so two
// same-job containers share one bridge.
type jobNetworks struct {
	pool   *subnetPool
	mu     sync.Mutex
	byJob  map[string]gocni.CNI
	locks  map[string]*sync.Mutex // per-job serialisation of bridge setup
}

func newJobNetworks(pool *subnetPool) *jobNetworks {
	return &jobNetworks{
		pool:  pool,
		byJob: map[string]gocni.CNI{},
		locks: map[string]*sync.Mutex{},
	}
}

// lockForJob returns a per-job mutex, creating one if missing. Held only
// around bridge provisioning — containerd.Start runs unlocked.
func (j *jobNetworks) lockForJob(jobID string) *sync.Mutex {
	j.mu.Lock()
	defer j.mu.Unlock()
	m, ok := j.locks[jobID]
	if !ok {
		m = &sync.Mutex{}
		j.locks[jobID] = m
	}
	return m
}

// ensure returns a gocni client configured with this job's conflist. It
// allocates a subnet from the pool on first call, reuses the same
// subnet on subsequent calls for the same jobID.
func (j *jobNetworks) ensure(jobID string) (gocni.CNI, error) {
	j.mu.Lock()
	if cli, ok := j.byJob[jobID]; ok {
		j.mu.Unlock()
		return cli, nil
	}
	j.mu.Unlock()

	subnet, err := j.pool.Acquire(jobID)
	if err != nil {
		return nil, fmt.Errorf("%w: allocate subnet: %v", output.ErrRuntimeUnavailable, err)
	}
	conflist := jobCNIConfig(jobID, subnet)
	cli, err := gocni.New(gocni.WithConfListBytes(conflist))
	if err != nil {
		return nil, fmt.Errorf("%w: cni init job %s: %v", output.ErrRuntimeUnavailable, jobID, err)
	}

	j.mu.Lock()
	// Double-check: another goroutine may have raced us in; prefer the
	// earlier client so we do not fragment state.
	if existing, ok := j.byJob[jobID]; ok {
		j.mu.Unlock()
		return existing, nil
	}
	j.byJob[jobID] = cli
	j.mu.Unlock()
	return cli, nil
}

// drop evicts jobID from the cache and releases its subnet. Callers must
// have already torn down the bridge on the host (gocni does not have a
// "destroy network" call — link removal is up to the adapter).
func (j *jobNetworks) drop(jobID string) {
	j.mu.Lock()
	delete(j.byJob, jobID)
	delete(j.locks, jobID)
	j.mu.Unlock()
	j.pool.Release(jobID)
}

// setupCNIBridge attaches the container's netns to the job's per-job
// bridge. The caller owns per-container serialisation; this function
// serialises per-job bridge creation internally so two same-job
// containers created concurrently cannot race the conflist init.
func (r *Runtime) setupCNIBridge(ctx context.Context, c containerd.Container, task containerd.Task, jobID string) error {
	if r.networks == nil {
		return fmt.Errorf("%w: cni job networks not initialised", output.ErrRuntimeUnavailable)
	}
	lock := r.networks.lockForJob(jobID)
	lock.Lock()
	cli, err := r.networks.ensure(jobID)
	lock.Unlock()
	if err != nil {
		return err
	}
	netns := fmt.Sprintf("/proc/%d/ns/net", task.Pid())
	if _, err := cli.Setup(ctx, cniFullID(ctx, c.ID()), netns); err != nil {
		return fmt.Errorf("%w: cni setup: %v", output.ErrRuntimeUnavailable, err)
	}
	return nil
}

// removeCNIIfEnabled tears down the container's attachment to its job
// bridge. It intentionally does NOT drop the job network even when this
// is the last container — the Runtime.Remove caller polls List() to
// decide whether the bridge is orphaned, so the decision lives at the
// lifecycle layer, not here.
func (r *Runtime) removeCNIIfEnabled(ctx context.Context, c containerd.Container) error {
	exts, err := c.Extensions(ctx)
	if err != nil {
		return err
	}
	raw, ok := exts[ctrCniMetadataExtension]
	if !ok {
		return nil
	}
	v, err := typeurl.UnmarshalAny(raw)
	if err != nil {
		return fmt.Errorf("cni metadata: %w", err)
	}
	meta, ok := v.(*ctrNetworkMetaData)
	if !ok || !meta.EnableCni {
		return nil
	}
	// Pick the right CNI client: per-job when the metadata carries one,
	// otherwise fall back to the default conf so pre-plan-05 containers
	// still tear down cleanly during a rolling upgrade.
	var cli gocni.CNI
	if meta.JobID != "" && r.networks != nil {
		cli, err = r.networks.ensure(meta.JobID)
	} else {
		cli, err = gocni.New(gocni.WithDefaultConf)
	}
	if err != nil {
		return err
	}
	if err := cli.Remove(ctx, cniFullID(ctx, c.ID()), ""); err != nil {
		return err
	}
	return nil
}
