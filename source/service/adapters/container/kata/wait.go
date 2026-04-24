package kata

import (
	"context"
	"fmt"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"
	"naokiagents/service/core/ports/output"
)

// WaitStoppedExit polls until the container's task reports [containerd.Stopped] and returns its exit status.
func (r *Runtime) WaitStoppedExit(ctx context.Context, id string, timeout time.Duration) (uint32, error) {
	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		c, err := r.cli.LoadContainer(ctx, id)
		if err != nil {
			if errdefs.IsNotFound(err) {
				return 0, fmt.Errorf("%w: %v", output.ErrContainerNotFound, err)
			}
			return 0, wrapContainerdErr(err)
		}
		task, err := c.Task(ctx, nil)
		if err != nil {
			if errdefs.IsNotFound(err) {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return 0, wrapContainerdErr(err)
		}
		st, err := task.Status(ctx)
		if err != nil {
			return 0, wrapContainerdErr(err)
		}
		if st.Status == containerd.Stopped {
			return st.ExitStatus, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0, fmt.Errorf("timeout waiting for container %s to stop", id)
}

// WaitExited polls until the container's task reports [containerd.Stopped] or ctx is done.
func (r *Runtime) WaitExited(ctx context.Context, id string, timeout time.Duration) error {
	_, err := r.WaitStoppedExit(ctx, id, timeout)
	return err
}
