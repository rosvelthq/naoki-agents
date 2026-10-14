package mock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	ecosystemcontract "naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/pod"
)

// Runtime is an in-memory execution backend for [Provider] and unit tests.
type Runtime struct {
	mu         sync.Mutex
	containers map[string]*envState
	logRetain  map[string]retainedLog
	seq        atomic.Uint64

	// ExecFunc scripts Exec results. When nil, Exec returns a zero exit with empty pod.
	ExecFunc func(id string, cmd []string) (ecosystemcontract.ExecResult, error)
	// FailOn injects errors for operation names: Create, Start, Stop, Remove, Exec, Logs.
	FailOn map[string]error

	// LastCreateImage records the image from the most recent Create (tests only).
	LastCreateImage string
}

type envState struct {
	cfg       createConfig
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

func (r *Runtime) Create(ctx context.Context, cfg createConfig) (string, error) {
	if err := r.fail("Create"); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if cfg.Image == "" {
		return "", fmt.Errorf("container image is required: %w", pod.ErrImageNotFound)
	}
	if err := cfg.NetworkMode.Validate(); err != nil {
		return "", err
	}
	if cfg.NetworkMode == pod.NetBridge && cfg.JobID == "" {
		return "", pod.ErrEcosystemIDRequiredForBridge
	}
	r.LastCreateImage = cfg.Image

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.containers == nil {
		r.containers = make(map[string]*envState)
	}
	id := fmt.Sprintf("mock-%d", r.seq.Add(1))
	r.containers[id] = &envState{cfg: cfg, createdAt: time.Now()}
	return id, nil
}

// List returns metadata for every container whose labels contain every
// key=value pair in selector. Empty selector matches all.
func (r *Runtime) List(ctx context.Context, selector map[string]string) ([]listEntry, error) {
	if err := r.fail("List"); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]listEntry, 0, len(r.containers))
	for id, st := range r.containers {
		if !matchLabels(st.cfg.Labels, selector) {
			continue
		}
		labels := make(map[string]string, len(st.cfg.Labels))
		for k, v := range st.cfg.Labels {
			labels[k] = v
		}
		out = append(out, listEntry{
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
		return fmt.Errorf("%w", pod.ErrPodNotFound)
	}
	if st.running {
		return nil
	}
	st.running = true
	return nil
}

func (r *Runtime) Exec(ctx context.Context, id string, command []string, workdir string) (pod.ExecResult, error) {
	if err := r.fail("Exec"); err != nil {
		return pod.ExecResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return pod.ExecResult{}, err
	}
	_ = workdir

	r.mu.Lock()
	st, ok := r.containers[id]
	if !ok {
		r.mu.Unlock()
		return pod.ExecResult{}, fmt.Errorf("%w", pod.ErrPodNotFound)
	}
	if !st.running {
		r.mu.Unlock()
		return pod.ExecResult{}, errors.New("container must be started before exec")
	}
	r.mu.Unlock()

	if r.ExecFunc != nil {
		res, err := r.ExecFunc(id, command)
		if err != nil {
			return pod.ExecResult{}, err
		}
		r.mu.Lock()
		if st2, ok2 := r.containers[id]; ok2 {
			_, _ = st2.stdout.WriteString(res.Stdout)
			_, _ = st2.stderr.WriteString(res.Stderr)
		}
		r.mu.Unlock()
		return res, nil
	}
	return pod.ExecResult{}, nil
}

func (r *Runtime) Terminal(ctx context.Context, id string, _ ecosystemcontract.TerminalOptions) (ecosystemcontract.TerminalSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	state, ok := r.containers[id]
	running := ok && state.running
	r.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("%w", pod.ErrPodNotFound)
	}
	if !running {
		return nil, errors.New("container must be started before terminal")
	}
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_, _ = io.Copy(server, server)
	}()
	return &echoTerminal{Conn: client}, nil
}

type echoTerminal struct{ net.Conn }

func (*echoTerminal) Resize(context.Context, uint16, uint16) error { return nil }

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
		return fmt.Errorf("%w", pod.ErrPodNotFound)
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
		return nil, nil, fmt.Errorf("%w", pod.ErrPodNotFound)
	}
	out := append([]byte(nil), st.stdout.Bytes()...)
	errBuf := append([]byte(nil), st.stderr.Bytes()...)
	return io.NopCloser(bytes.NewReader(out)), io.NopCloser(bytes.NewReader(errBuf)), nil
}

func resolveContainerMount(cfg createConfig, containerPath string) (hostAbs string, ok bool, readOnly bool, err error) {
	clean := path.Clean(containerPath)
	if !path.IsAbs(clean) {
		return "", false, false, fmt.Errorf("container path must be absolute")
	}
	var bestMount string
	var best pod.Mount
	for _, m := range cfg.Mounts {
		dest := path.Clean(m.Path)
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
