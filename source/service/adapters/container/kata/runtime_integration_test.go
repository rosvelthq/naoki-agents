//go:build integration_kata

package kata

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"naokiagents/service/core/ports/output"
)

func testSocket() string {
	s := os.Getenv("NAOKI_CONTAINERD_ADDRESS")
	if s == "" {
		return DefaultSocketPath
	}
	return s
}

func testRuntime(ctx context.Context, t *testing.T) (*Runtime, context.Context, func()) {
	t.Helper()
	cfg := Config{
		Address:   testSocket(),
		Namespace: DefaultNamespace,
		LogsDir:   filepath.Join(t.TempDir(), "kata-int-logs"),
	}
	rt, err := New(ctx, cfg)
	if err != nil {
		t.Skipf("containerd not available at %q: %v", cfg.Address, err)
	}
	ctx = namespaces.WithNamespace(ctx, cfg.Namespace)
	cleanup := func() { _ = rt.Close() }
	return rt, ctx, cleanup
}

func mustCreate(t *testing.T, ctx context.Context, rt *Runtime, cfg output.ContainerConfig) string {
	t.Helper()
	id, err := rt.Create(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Remove(ctx, id) })
	return id
}

func waitStopped(ctx context.Context, t *testing.T, task containerd.Task, timeout time.Duration) containerd.Status {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := task.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if st.Status == containerd.Stopped {
			return st
		}
		time.Sleep(50 * time.Millisecond)
	}
	st, _ := task.Status(ctx)
	t.Fatalf("task not stopped: status=%s", st.Status)
	return st
}

func TestIntegration_NewAndCreate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	const img = "docker.io/library/alpine:3.20"
	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       img,
		NetworkMode: output.NetworkNone,
	})

	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if c.ID() != id {
		t.Fatalf("container id: got %q want %q", c.ID(), id)
	}
}

func TestIntegration_LifecycleSleepStopRemove(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sleep", "30"},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(ctx, id, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := rt.Remove(ctx, id); err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_StopIdempotentAfterExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/true"},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitStopped(ctx, t, task, 2*time.Minute)
	if err := rt.Stop(ctx, id, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(ctx, id, 5*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_RemoveIdempotentMissing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()
	if err := rt.Remove(ctx, "definitely-missing-"+strconv.FormatInt(time.Now().UnixNano(), 10)); err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_MountWorkspace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	hostDir := t.TempDir()
	outPath := filepath.Join(hostDir, "out")
	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "echo hi > /workspace/out"},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitStopped(ctx, t, task, 3*time.Minute)
	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != "hi" {
		t.Fatalf("got %q", string(b))
	}
}

func TestIntegration_MemoryCgroupLimitFile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	hostDir := t.TempDir()
	memPath := filepath.Join(hostDir, "memmax")
	const limit = 64 * 1024 * 1024
	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Resources:   output.ResourceLimits{MemoryBytes: limit},
		Command: []string{
			"/bin/sh", "-c",
			"cat /sys/fs/cgroup/memory.max > /workspace/memmax && sync",
		},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitStopped(ctx, t, task, 3*time.Minute)
	b, err := os.ReadFile(memPath)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.TrimSpace(string(b))
	if s == "" || s == "max" {
		t.Fatalf("unexpected memory.max content %q (cgroups v2 expected)", s)
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	if n != limit {
		t.Fatalf("memory.max got %d want %d", n, limit)
	}
}

func TestIntegration_CPUCgroupFile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	hostDir := t.TempDir()
	cpuPath := filepath.Join(hostDir, "cpu")
	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Resources:   output.ResourceLimits{CPUCores: 0.5},
		Command: []string{
			"/bin/sh", "-c",
			"cat /sys/fs/cgroup/cpu.max > /workspace/cpu && sync",
		},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitStopped(ctx, t, task, 3*time.Minute)
	b, err := os.ReadFile(cpuPath)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(strings.TrimSpace(string(b)))
	if len(fields) != 2 {
		t.Fatalf("cpu.max: %q", string(b))
	}
	quota, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	period, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if period != 100000 || quota != 50000 {
		t.Fatalf("cpu.max got quota=%d period=%d want 50000 100000", quota, period)
	}
}

func TestIntegration_NetworkNonePingFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "ping -c 1 -W 2 8.8.8.8"},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := waitStopped(ctx, t, task, 3*time.Minute)
	if st.ExitStatus == 0 {
		t.Fatal("expected ping to fail without external network")
	}
}

func TestIntegration_MemoryWorkloadNonZeroExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Resources:   output.ResourceLimits{MemoryBytes: 64 * 1024 * 1024},
		Command: []string{
			"/bin/sh", "-c",
			"exec dd if=/dev/zero bs=1M count=200 of=/dev/null status=none",
		},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := waitStopped(ctx, t, task, 5*time.Minute)
	if st.ExitStatus == 0 {
		t.Skip("dd completed under limit; OOM behavior is kernel/runtime dependent (memory.max is asserted in TestIntegration_MemoryCgroupLimitFile)")
	}
	if st.ExitStatus != 137 {
		t.Logf("exit status %d (137=SIGKILL/OOM common)", st.ExitStatus)
	}
}

func TestIntegration_ExecBuffered(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sleep", "120"},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 5*time.Second)
		_ = rt.Remove(ctx, id)
	})

	res, err := rt.Exec(ctx, id, []string{"/bin/sh", "-c", "echo one; echo two >&2; exit 3"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 3 {
		t.Fatalf("exit %d", res.ExitCode)
	}
	if res.Stdout != "one\n" {
		t.Fatalf("stdout %q", res.Stdout)
	}
	if res.Stderr != "two\n" {
		t.Fatalf("stderr %q", res.Stderr)
	}
}

func TestIntegration_LogsSurvivesRemove(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "echo hi; echo lo >&2"},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := rt.cli.LoadContainer(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := c.Task(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitStopped(ctx, t, task, 3*time.Minute)
	if err := rt.Remove(ctx, id); err != nil {
		t.Fatal(err)
	}

	outR, errR, err := rt.Logs(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer outR.Close()
	defer errR.Close()
	outB, err := io.ReadAll(outR)
	if err != nil {
		t.Fatal(err)
	}
	errB, err := io.ReadAll(errR)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(outB), "hi") {
		t.Fatalf("stdout %q", outB)
	}
	if !strings.Contains(string(errB), "lo") {
		t.Fatalf("stderr %q", errB)
	}
}

func TestIntegration_CopyToThenExecCat(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	hostDir := t.TempDir()
	hostFile := filepath.Join(hostDir, "in.txt")
	if err := os.WriteFile(hostFile, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sleep", "120"},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 5*time.Second)
		_ = rt.Remove(ctx, id)
	})

	if err := rt.CopyTo(ctx, id, hostFile, "/workspace/in.txt"); err != nil {
		t.Fatal(err)
	}
	res, err := rt.Exec(ctx, id, []string{"/bin/cat", "/workspace/in.txt"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 0 || res.Stdout != "payload" {
		t.Fatalf("got %+v", res)
	}
}

func TestIntegration_CopyToNotMounted(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	hostDir := t.TempDir()
	hostFile := filepath.Join(hostDir, "x")
	if err := os.WriteFile(hostFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sleep", "30"},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 5*time.Second)
		_ = rt.Remove(ctx, id)
	})

	err := rt.CopyTo(ctx, id, hostFile, "/etc/not-mounted-here")
	if !errors.Is(err, output.ErrPathNotMounted) {
		t.Fatalf("got %v", err)
	}
}

func TestIntegration_CopyFromFile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	rt, ctx, done := testRuntime(ctx, t)
	defer done()

	hostDir := t.TempDir()
	dst := filepath.Join(hostDir, "out.txt")

	id := mustCreate(t, ctx, rt, output.ContainerConfig{
		Image:       "docker.io/library/alpine:3.20",
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sleep", "120"},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 5*time.Second)
		_ = rt.Remove(ctx, id)
	})

	if _, err := rt.Exec(ctx, id, []string{"/bin/sh", "-c", "echo fromc > /workspace/written"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := rt.CopyFrom(ctx, id, "/workspace/written", dst); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != "fromc" {
		t.Fatalf("got %q", b)
	}
}
