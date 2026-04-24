package mock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"naokiagents/service/core/ports/output"
)

// Runtime is an in-memory [output.ContainerRuntime] for unit tests.
type Runtime struct {
	mu         sync.Mutex
	containers map[string]*containerState
	logRetain  map[string]retainedLog
	seq        atomic.Uint64

	// ExecFunc scripts Exec results. When nil, Exec returns a zero exit with empty output.
	ExecFunc func(id string, cmd []string) (output.ExecResult, error)
	// FailOn injects errors for operation names: Create, Start, Stop, Remove, Exec, CopyTo, CopyFrom, Logs.
	FailOn map[string]error
}

var _ output.ContainerRuntime = (*Runtime)(nil)

type containerState struct {
	cfg       output.ContainerConfig
	running   bool
	stdout    bytes.Buffer
	stderr    bytes.Buffer
	createdAt time.Time
}

type retainedLog struct {
	out []byte
	err []byte
}

func (r *Runtime) fail(op string) error {
	if r.FailOn == nil {
		return nil
	}
	return r.FailOn[op]
}

func (r *Runtime) Create(ctx context.Context, cfg output.ContainerConfig) (string, error) {
	if err := r.fail("Create"); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if cfg.Image == "" {
		return "", fmt.Errorf("container image is required: %w", output.ErrImageNotFound)
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return "", err
	}
	if cfg.NetworkMode == output.NetworkBridge && cfg.JobID == "" {
		return "", output.ErrJobIDRequiredForBridge
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.containers == nil {
		r.containers = make(map[string]*containerState)
	}
	id := fmt.Sprintf("mock-%d", r.seq.Add(1))
	r.containers[id] = &containerState{cfg: cfg, createdAt: time.Now()}
	return id, nil
}

// List returns metadata for every container whose labels contain every
// key=value pair in selector. Empty selector matches all.
func (r *Runtime) List(ctx context.Context, selector map[string]string) ([]output.ContainerInfo, error) {
	if err := r.fail("List"); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]output.ContainerInfo, 0, len(r.containers))
	for id, st := range r.containers {
		if !matchLabels(st.cfg.Labels, selector) {
			continue
		}
		labels := make(map[string]string, len(st.cfg.Labels))
		for k, v := range st.cfg.Labels {
			labels[k] = v
		}
		out = append(out, output.ContainerInfo{
			ID:        id,
			Labels:    labels,
			CreatedAt: st.createdAt,
		})
	}
	return out, nil
}

func matchLabels(have, want map[string]string) bool {
	for k, v := range want {
		if have[k] != v {
			return false
		}
	}
	return true
}

func (r *Runtime) Start(ctx context.Context, id string) error {
	if err := r.fail("Start"); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.containers[id]
	if !ok {
		return fmt.Errorf("%w", output.ErrContainerNotFound)
	}
	if st.running {
		return nil
	}
	st.running = true
	return nil
}

func (r *Runtime) Exec(ctx context.Context, id string, command []string, workdir string) (output.ExecResult, error) {
	if err := r.fail("Exec"); err != nil {
		return output.ExecResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return output.ExecResult{}, err
	}
	_ = workdir

	r.mu.Lock()
	st, ok := r.containers[id]
	if !ok {
		r.mu.Unlock()
		return output.ExecResult{}, fmt.Errorf("%w", output.ErrContainerNotFound)
	}
	if !st.running {
		r.mu.Unlock()
		return output.ExecResult{}, errors.New("container must be started before exec")
	}
	r.mu.Unlock()

	if r.ExecFunc != nil {
		res, err := r.ExecFunc(id, command)
		if err != nil {
			return output.ExecResult{}, err
		}
		r.mu.Lock()
		if st2, ok2 := r.containers[id]; ok2 {
			_, _ = st2.stdout.WriteString(res.Stdout)
			_, _ = st2.stderr.WriteString(res.Stderr)
		}
		r.mu.Unlock()
		return res, nil
	}
	return output.ExecResult{}, nil
}

func (r *Runtime) Stop(ctx context.Context, id string, timeout time.Duration) error {
	if err := r.fail("Stop"); err != nil {
		return err
	}
	_ = timeout
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.containers[id]
	if !ok {
		return fmt.Errorf("%w", output.ErrContainerNotFound)
	}
	if !st.running {
		return nil
	}
	st.running = false
	return nil
}

func (r *Runtime) Remove(ctx context.Context, id string) error {
	if err := r.fail("Remove"); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.containers[id]
	if !ok {
		return nil
	}
	if r.logRetain == nil {
		r.logRetain = make(map[string]retainedLog)
	}
	r.logRetain[id] = retainedLog{
		out: append([]byte(nil), st.stdout.Bytes()...),
		err: append([]byte(nil), st.stderr.Bytes()...),
	}
	delete(r.containers, id)
	return nil
}

func (r *Runtime) CopyTo(ctx context.Context, id, hostPath, containerPath string) error {
	if err := r.fail("CopyTo"); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	st, ok := r.containers[id]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w", output.ErrContainerNotFound)
	}
	if !st.running {
		return errors.New("container must be started before copy")
	}
	hostDest, ok, ro, err := resolveContainerMount(st.cfg, containerPath)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w", output.ErrPathNotMounted)
	}
	if ro {
		return errors.New("read-only mount")
	}
	if err := copyPath(hostPath, hostDest); err != nil {
		return err
	}
	return nil
}

func (r *Runtime) CopyFrom(ctx context.Context, id, containerPath, hostPath string) error {
	if err := r.fail("CopyFrom"); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	st, ok := r.containers[id]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w", output.ErrContainerNotFound)
	}
	if !st.running {
		return errors.New("container must be started before copy")
	}
	hostSrc, ok, _, err := resolveContainerMount(st.cfg, containerPath)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w", output.ErrPathNotMounted)
	}
	return copyPath(hostSrc, hostPath)
}

func (r *Runtime) Logs(ctx context.Context, id string) (io.ReadCloser, io.ReadCloser, error) {
	if err := r.fail("Logs"); err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if snap, ok := r.logRetain[id]; ok {
		return io.NopCloser(bytes.NewReader(append([]byte(nil), snap.out...))),
			io.NopCloser(bytes.NewReader(append([]byte(nil), snap.err...))), nil
	}
	st, ok := r.containers[id]
	if !ok {
		return nil, nil, fmt.Errorf("%w", output.ErrContainerNotFound)
	}
	out := append([]byte(nil), st.stdout.Bytes()...)
	errBuf := append([]byte(nil), st.stderr.Bytes()...)
	return io.NopCloser(bytes.NewReader(out)), io.NopCloser(bytes.NewReader(errBuf)), nil
}

func resolveContainerMount(cfg output.ContainerConfig, containerPath string) (hostAbs string, ok bool, readOnly bool, err error) {
	clean := path.Clean(containerPath)
	if !path.IsAbs(clean) {
		return "", false, false, fmt.Errorf("container path must be absolute")
	}
	var bestMount string
	var best output.Mount
	for _, m := range cfg.Mounts {
		dest := path.Clean(m.ContainerPath)
		if dest == "/" {
			continue
		}
		if clean == dest || strings.HasPrefix(clean, dest+"/") {
			if len(dest) > len(bestMount) {
				bestMount = dest
				best = m
			}
		}
	}
	if bestMount == "" {
		return "", false, false, nil
	}
	var rel string
	switch {
	case clean == bestMount:
		rel = "."
	case strings.HasPrefix(clean, bestMount+"/"):
		rel = strings.TrimPrefix(clean, bestMount+"/")
	default:
		return "", false, false, nil
	}
	root := filepath.Clean(best.HostPath)
	joined := filepath.Join(root, filepath.FromSlash(rel))
	joined = filepath.Clean(joined)
	if !pathWithin(root, joined) {
		return "", false, false, nil
	}
	return joined, true, best.ReadOnly, nil
}

func pathWithin(root, p string) bool {
	root = filepath.Clean(root)
	p = filepath.Clean(p)
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func copyPath(src, dst string) error {
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return copyDir(src, dst)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, fi.Mode().Perm())
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}
