package kata

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	specs "github.com/opencontainers/runtime-spec/specs-go"
	"naokiagents/service/core/ports/output"
)

func linuxTestPlatform() string {
	if runtime.GOARCH == "amd64" {
		return "linux/amd64"
	}
	return "linux/arm64"
}

func TestEnvToSlice_sortedKeys(t *testing.T) {
	t.Parallel()
	got := envToSlice(map[string]string{"b": "2", "a": "1"})
	want := []string{"a=1", "b=2"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestMountOpts(t *testing.T) {
	t.Parallel()
	ctx := namespaces.WithNamespace(context.Background(), "ns")
	c := &containers.Container{ID: "c1"}
	var s oci.Spec
	if err := oci.WithDefaultSpecForPlatform(linuxTestPlatform())(ctx, nil, c, &s); err != nil {
		t.Fatal(err)
	}
	mounts := []output.Mount{
		{HostPath: "/host/w", ContainerPath: "/workspace", ReadOnly: false},
		{HostPath: "/host/ro", ContainerPath: "/ro", ReadOnly: true},
	}
	if err := oci.ApplyOpts(ctx, nil, c, &s, mountOpts(mounts)...); err != nil {
		t.Fatal(err)
	}
	if len(s.Mounts) < 2 {
		t.Fatalf("mounts: %+v", s.Mounts)
	}
	var foundW, foundRO bool
	for _, m := range s.Mounts {
		if m.Destination == "/workspace" {
			foundW = true
			if m.Source != "/host/w" || m.Type != "bind" {
				t.Fatalf("workspace mount: %+v", m)
			}
			if !containsOpt(m.Options, "rw") || !containsOpt(m.Options, "rbind") {
				t.Fatalf("options: %v", m.Options)
			}
		}
		if m.Destination == "/ro" {
			foundRO = true
			if !containsOpt(m.Options, "ro") {
				t.Fatalf("ro options: %v", m.Options)
			}
		}
	}
	if !foundW || !foundRO {
		t.Fatal("expected bind mounts missing")
	}
}

func containsOpt(opts []string, want string) bool {
	for _, o := range opts {
		if o == want {
			return true
		}
	}
	return false
}

func TestResourceOpts_zeroMeansNone(t *testing.T) {
	t.Parallel()
	ctx := namespaces.WithNamespace(context.Background(), "ns")
	c := &containers.Container{ID: "c1"}
	var s oci.Spec
	if err := oci.WithDefaultSpecForPlatform(linuxTestPlatform())(ctx, nil, c, &s); err != nil {
		t.Fatal(err)
	}
	if err := oci.ApplyOpts(ctx, nil, c, &s, resourceOpts(output.ResourceLimits{})...); err != nil {
		t.Fatal(err)
	}
	if s.Linux != nil && s.Linux.Resources != nil {
		if s.Linux.Resources.Memory != nil && s.Linux.Resources.Memory.Limit != nil {
			t.Fatal("unexpected memory limit")
		}
		if s.Linux.Resources.CPU != nil && s.Linux.Resources.CPU.Quota != nil {
			t.Fatal("unexpected cpu quota")
		}
	}
}

func TestResourceOpts_memoryAndCPU(t *testing.T) {
	t.Parallel()
	ctx := namespaces.WithNamespace(context.Background(), "ns")
	c := &containers.Container{ID: "c1"}
	var s oci.Spec
	if err := oci.WithDefaultSpecForPlatform(linuxTestPlatform())(ctx, nil, c, &s); err != nil {
		t.Fatal(err)
	}
	lim := output.ResourceLimits{
		MemoryBytes: 64 * 1024 * 1024,
		CPUCores:    0.5,
	}
	if err := oci.ApplyOpts(ctx, nil, c, &s, resourceOpts(lim)...); err != nil {
		t.Fatal(err)
	}
	if s.Linux == nil || s.Linux.Resources == nil || s.Linux.Resources.Memory == nil || s.Linux.Resources.Memory.Limit == nil {
		t.Fatal("expected memory limit")
	}
	if got := *s.Linux.Resources.Memory.Limit; got != int64(lim.MemoryBytes) {
		t.Fatalf("memory limit: got %d", got)
	}
	if s.Linux.Resources.CPU == nil || s.Linux.Resources.CPU.Quota == nil || s.Linux.Resources.CPU.Period == nil {
		t.Fatal("expected cpu cfs")
	}
	if *s.Linux.Resources.CPU.Period != 100000 || *s.Linux.Resources.CPU.Quota != 50000 {
		t.Fatalf("cpu: quota=%v period=%v", *s.Linux.Resources.CPU.Quota, *s.Linux.Resources.CPU.Period)
	}
}

func TestNetworkOpts_noneHostBridge(t *testing.T) {
	t.Parallel()
	ctx := namespaces.WithNamespace(context.Background(), "ns")
	c := &containers.Container{ID: "c1"}

	t.Run("none", func(t *testing.T) {
		var s oci.Spec
		if err := oci.WithDefaultSpecForPlatform(linuxTestPlatform())(ctx, nil, c, &s); err != nil {
			t.Fatal(err)
		}
		if err := oci.ApplyOpts(ctx, nil, c, &s, networkOpts(output.NetworkNone, nil)...); err != nil {
			t.Fatal(err)
		}
		if !hasNS(s, specs.NetworkNamespace, "") {
			t.Fatalf("linux ns: %+v", s.Linux.Namespaces)
		}
	})

	t.Run("host", func(t *testing.T) {
		var s oci.Spec
		if err := oci.WithDefaultSpecForPlatform(linuxTestPlatform())(ctx, nil, c, &s); err != nil {
			t.Fatal(err)
		}
		if err := oci.ApplyOpts(ctx, nil, c, &s, networkOpts(output.NetworkHost, nil)...); err != nil {
			t.Fatal(err)
		}
		for _, n := range s.Linux.Namespaces {
			if n.Type == specs.NetworkNamespace {
				t.Fatalf("expected host network (no network ns entry), got %+v", s.Linux.Namespaces)
			}
		}
	})

	t.Run("bridge annotation", func(t *testing.T) {
		var s oci.Spec
		if err := oci.WithDefaultSpecForPlatform(linuxTestPlatform())(ctx, nil, c, &s); err != nil {
			t.Fatal(err)
		}
		ports := []output.PortMapping{{HostPort: 8080, ContainerPort: 80, Protocol: "tcp"}}
		if err := oci.ApplyOpts(ctx, nil, c, &s, networkOpts(output.NetworkBridge, ports)...); err != nil {
			t.Fatal(err)
		}
		raw, ok := s.Annotations[annotationCNIPortMappings]
		if !ok {
			t.Fatal("missing portmap annotation")
		}
		var decoded []output.PortMapping
		if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
			t.Fatal(err)
		}
		if len(decoded) != 1 || decoded[0].HostPort != 8080 || decoded[0].ContainerPort != 80 {
			t.Fatalf("decoded: %+v", decoded)
		}
	})
}

func hasNS(s oci.Spec, typ specs.LinuxNamespaceType, path string) bool {
	for _, n := range s.Linux.Namespaces {
		if n.Type == typ && n.Path == path {
			return true
		}
	}
	return false
}
