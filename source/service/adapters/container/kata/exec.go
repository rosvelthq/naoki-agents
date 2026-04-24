package kata

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/oklog/ulid/v2"
	"naokiagents/service/core/ports/output"
)

// Exec runs cmd inside a running container and returns buffered output.
func (r *Runtime) Exec(ctx context.Context, id string, cmd []string, workdir string) (output.ExecResult, error) {
	if len(cmd) == 0 {
		return output.ExecResult{}, fmt.Errorf("exec command is empty")
	}

	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)
	c, err := r.cli.LoadContainer(ctx, id)
	if err != nil {
		return output.ExecResult{}, wrapContainerdErr(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		return output.ExecResult{}, wrapContainerdErr(err)
	}
	st, err := task.Status(ctx)
	if err != nil {
		return output.ExecResult{}, wrapContainerdErr(err)
	}
	if st.Status != containerd.Running {
		return output.ExecResult{}, fmt.Errorf("exec requires running container: task status %s", st.Status)
	}

	spec, err := c.Spec(ctx)
	if err != nil {
		return output.ExecResult{}, wrapContainerdErr(err)
	}
	if spec.Process == nil {
		return output.ExecResult{}, fmt.Errorf("container has no process in OCI spec")
	}

	pspec := *spec.Process
	pspec.Args = append([]string(nil), cmd...)
	pspec.Terminal = false
	if workdir != "" {
		pspec.Cwd = workdir
	}

	var stdout, stderr bytes.Buffer
	fifoRoot := filepath.Join(r.cfg.LogsDir, ".fifo")
	if err := os.MkdirAll(fifoRoot, 0o700); err != nil {
		return output.ExecResult{}, err
	}
	creator := cio.NewCreator(
		cio.WithFIFODir(fifoRoot),
		cio.WithStreams(nil, &stdout, &stderr),
	)

	execID := "exec-" + shortExecULID()
	proc, err := task.Exec(ctx, execID, &pspec, creator)
	if err != nil {
		return output.ExecResult{}, wrapContainerdErr(err)
	}
	defer func() {
		_, _ = proc.Delete(ctx)
	}()

	statusC, err := proc.Wait(ctx)
	if err != nil {
		return output.ExecResult{}, wrapContainerdErr(err)
	}
	if err := proc.Start(ctx); err != nil {
		return output.ExecResult{}, wrapContainerdErr(err)
	}

	s := <-statusC
	code, _, waitErr := s.Result()
	if waitErr != nil {
		return output.ExecResult{}, wrapContainerdErr(waitErr)
	}

	return output.ExecResult{
		ExitCode: int(code),
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}

func shortExecULID() string {
	entropy := ulid.Monotonic(rand.Reader, 0)
	return ulid.MustNew(ulid.Timestamp(time.Now()), entropy).String()
}
