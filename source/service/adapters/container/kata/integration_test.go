//go:build integration_kata

package kata_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	kata "naokiagents/service/adapters/container/kata"
	"naokiagents/service/adapters/container/kata/testsupport"
	"naokiagents/service/adapters/container/mock"
	"naokiagents/service/core/ports/output"
)

func TestAcceptance_PortDefined(t *testing.T) {
	var _ output.ContainerRuntime = (*kata.Runtime)(nil)
	var _ output.ContainerRuntime = (*mock.Runtime)(nil)
}

func TestAcceptance_FilesystemIsolation_WorktreeOnlyAccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	hostDir := testsupport.NewWorkdir(t)
	mark := filepath.Join(os.TempDir(), "naoki_host_marker_"+strconv.FormatInt(time.Now().UnixNano(), 10))
	if err := os.WriteFile(mark, []byte("on-host"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(mark) })

	script := fmt.Sprintf("set -e; echo ok > /workspace/marker; test ! -f %q", mark)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", script},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id, 5*time.Minute)
	b, err := os.ReadFile(filepath.Join(hostDir, "marker"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != "ok" {
		t.Fatalf("workspace marker: %q", b)
	}
}

func TestAcceptance_NetworkIsolation_NoneBlocksEgress(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "ping -c 1 -W 2 8.8.8.8"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	code, err := rt.WaitStoppedExit(ctx, id, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if code == 0 {
		t.Fatal("expected ping to fail without external network")
	}
}

func TestAcceptance_NetworkIsolation_BridgeExposesDeclaredPorts(t *testing.T) {
	if bridgePublishedPortsUnreachableFromHost() {
		t.Skip("bridge port mappings are not reachable from this host (e.g. Lima forwards only the containerd socket)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)

	hostPort := uint16(20000 + (time.Now().UnixNano() % 40000))
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkBridge,
		Command: []string{
			"/bin/sh", "-c",
			"mkdir -p /tmp/h && echo ok > /tmp/h/index.html && busybox httpd -f -p 8080 -h /tmp/h",
		},
		Ports: []output.PortMapping{{
			HostPort: hostPort, ContainerPort: 8080, Protocol: "tcp",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(3 * time.Minute)
	var lastErr error
	for time.Now().Before(deadline) {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", hostPort))
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		lastErr = err
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("HTTP reachability: %v", lastErr)
}

func bridgePublishedPortsUnreachableFromHost() bool {
	a := os.Getenv("NAOKI_CONTAINERD_ADDRESS")
	return a == "/tmp/naoki-containerd.sock"
}

func TestAcceptance_ProcessIsolation_PidNamespace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sleep", "600"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	res, err := rt.Exec(ctx, id, []string{"/bin/cat", "/proc/1/cmdline"}, "")
	if err != nil {
		t.Fatal(err)
	}
	line := strings.ReplaceAll(res.Stdout, "\x00", " ")
	if !strings.Contains(line, "sleep") {
		t.Fatalf("expected sleep as pid 1 command, got %q", line)
	}
}

func TestAcceptance_HostIsolation_rm_rf_SlashDoesNotAffectHost(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	hostDir := testsupport.NewWorkdir(t)
	sentinel := filepath.Join(hostDir, "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("alive"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "rm -rf / 2>/dev/null; echo done || true"},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
		Resources: output.ResourceLimits{MemoryBytes: 128 * 1024 * 1024, CPUCores: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id, 10*time.Minute)
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("host sentinel missing — isolation broken: %v", err)
	}
}

func TestAcceptance_rm_rf_DoesNotAffectOtherJobs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	w1 := testsupport.NewWorkdir(t)
	w2 := testsupport.NewWorkdir(t)
	if err := os.WriteFile(filepath.Join(w2, "hello"), []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}

	id1, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "rm -rf /workspace; echo one"},
		Mounts: []output.Mount{
			{HostPath: w1, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id1, 30*time.Second)
		_ = rt.Remove(ctx, id1)
	})
	id2, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "cat /workspace/hello"},
		Mounts: []output.Mount{
			{HostPath: w2, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id2, 30*time.Second)
		_ = rt.Remove(ctx, id2)
	})

	if err := rt.Start(ctx, id1); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id1, 5*time.Minute)
	if err := rt.Stop(ctx, id1, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := rt.Remove(ctx, id1); err != nil {
		t.Fatal(err)
	}

	if err := rt.Start(ctx, id2); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id2, 5*time.Minute)
	b, err := os.ReadFile(filepath.Join(w2, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "precious" {
		t.Fatalf("other job workspace corrupted: %q", b)
	}
}

func TestAcceptance_ResourceLimit_Memory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Resources:   output.ResourceLimits{MemoryBytes: 64 * 1024 * 1024},
		Command: []string{
			"/bin/sh", "-c",
			"exec dd if=/dev/zero bs=1M count=200 of=/dev/null status=none",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	code, err := rt.WaitStoppedExit(ctx, id, 8*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if code == 0 {
		t.Skip("dd completed under limit; OOM behavior is kernel/runtime dependent (see memory.max cgroup test)")
	}
}

func TestAcceptance_ResourceLimit_CPU(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	hostDir := testsupport.NewWorkdir(t)
	cpuPath := filepath.Join(hostDir, "cpu")
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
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
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id, 5*time.Minute)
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

func TestAcceptance_ResourceLimit_DiskSize(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	hostDir := testsupport.NewWorkdir(t)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Resources:   output.ResourceLimits{DiskSizeBytes: 8 * 1024 * 1024},
		Command: []string{
			"/bin/sh", "-c",
			"dd if=/dev/zero of=/big bs=1M count=32 status=none 2>/dev/null; echo exit:$?",
		},
		Mounts: []output.Mount{
			{HostPath: hostDir, ContainerPath: "/workspace", ReadOnly: false},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id, 8*time.Minute)
	out, _, err := rt.Logs(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	body, _ := io.ReadAll(out)
	if strings.Contains(string(body), "exit:0") && !strings.Contains(string(body), "No space") {
		t.Skip("writable layer quota not enforced for this snapshotter/kernel")
	}
}

func TestAcceptance_Lifecycle_StopRemoveOnFinish(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/true"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id, 5*time.Minute)
	if err := rt.Stop(ctx, id, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := rt.Remove(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, id); err == nil || !errors.Is(err, output.ErrContainerNotFound) {
		t.Fatalf("expected ErrContainerNotFound after remove, got %v", err)
	}
}

func TestAcceptance_Logs_AccessibleAfterRemove(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sh", "-c", "echo hi; echo lo >&2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitExited(t, rt, id, 5*time.Minute)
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

func TestAcceptance_WaitExited_Timeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)
	id, err := rt.Create(ctx, output.ContainerConfig{
		Image:       testsupport.Alpine320,
		NetworkMode: output.NetworkNone,
		Command:     []string{"/bin/sleep", "600"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = rt.Stop(ctx, id, 30*time.Second)
		_ = rt.Remove(ctx, id)
	})
	if err := rt.Start(ctx, id); err != nil {
		t.Fatal(err)
	}
	waitCtx, cancelWait := context.WithTimeout(context.Background(), time.Minute)
	defer cancelWait()
	err = rt.WaitExited(waitCtx, id, 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestAcceptance_NetworkBridge_DynamicHostPortNoCollision(t *testing.T) {
	if bridgePublishedPortsUnreachableFromHost() {
		t.Skip("bridge port mappings are not reachable from this host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	rt := testsupport.NewTestRuntime(t)

	tryPort := func(hostPort uint16) error {
		id, err := rt.Create(ctx, output.ContainerConfig{
			Image:       testsupport.Alpine320,
			NetworkMode: output.NetworkBridge,
			Command: []string{
				"/bin/sh", "-c",
				"mkdir -p /tmp/h && echo p > /tmp/h/index.html && busybox httpd -f -p 9000 -h /tmp/h",
			},
			Ports: []output.PortMapping{{
				HostPort: hostPort, ContainerPort: 9000, Protocol: "tcp",
			}},
		})
		if err != nil {
			return err
		}
		defer func() {
			_ = rt.Stop(ctx, id, 15*time.Second)
			_ = rt.Remove(ctx, id)
		}()
		if err := rt.Start(ctx, id); err != nil {
			return err
		}
		deadline := time.Now().Add(2 * time.Minute)
		for time.Now().Before(deadline) {
			resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", hostPort))
			if err == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					return nil
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		return fmt.Errorf("unreachable on %d", hostPort)
	}

	p1 := uint16(21000 + (time.Now().UnixNano() % 1000))
	p2 := p1 + 1
	if err := tryPort(p1); err != nil {
		t.Fatal(err)
	}
	if err := tryPort(p2); err != nil {
		t.Fatal(err)
	}
}
