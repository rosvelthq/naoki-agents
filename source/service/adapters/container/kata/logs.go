package kata

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/containerd/containerd/v2/pkg/cio"
)

// taskIOCreator returns a cio.Creator that persists the main task's stdout/stderr
// under LogsDir/<containerID>/{stdout,stderr}. Callers must pass the container ID
// used by containerd (same as Create's return value).
func (r *Runtime) taskIOCreator(containerID string) (cio.Creator, error) {
	dir := filepath.Join(r.cfg.LogsDir, containerID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	stdout, err := os.OpenFile(filepath.Join(dir, "stdout"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return nil, err
	}
	stderr, err := os.OpenFile(filepath.Join(dir, "stderr"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		_ = stdout.Close()
		return nil, err
	}
	fifoRoot := filepath.Join(r.cfg.LogsDir, ".fifo")
	if err := os.MkdirAll(fifoRoot, 0o700); err != nil {
		_ = stdout.Close()
		_ = stderr.Close()
		return nil, err
	}
	return cio.NewCreator(
		cio.WithFIFODir(fifoRoot),
		cio.WithStreams(nil, stdout, stderr),
	), nil
}

// Logs returns readers over persisted stdout/stderr for id. Files remain after Remove.
func (r *Runtime) Logs(ctx context.Context, id string) (io.ReadCloser, io.ReadCloser, error) {
	_ = ctx
	dir := filepath.Join(r.cfg.LogsDir, id)
	outF, err := os.Open(filepath.Join(dir, "stdout"))
	if err != nil {
		return nil, nil, translateFSErr(err)
	}
	errF, err := os.Open(filepath.Join(dir, "stderr"))
	if err != nil {
		_ = outF.Close()
		return nil, nil, translateFSErr(err)
	}
	return outF, errF, nil
}
