package kata

import (
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"
	specs "github.com/opencontainers/runtime-spec/specs-go"
)

func TestResolveMountedPath(t *testing.T) {
	t.Parallel()
	spec := &oci.Spec{
		Mounts: []specs.Mount{
			{Type: "bind", Source: "/host/a", Destination: "/a"},
			{Type: "bind", Source: "/host/w", Destination: "/workspace"},
		},
	}

	t.Run("nested under longest mount", func(t *testing.T) {
		t.Parallel()
		host, rel, ok, err := resolveMountedPath(spec, "/workspace/sub/file.txt")
		if err != nil || !ok {
			t.Fatalf("err=%v ok=%v", err, ok)
		}
		if host != "/host/w" || rel != "sub/file.txt" {
			t.Fatalf("got host=%q rel=%q", host, rel)
		}
	})

	t.Run("mount root", func(t *testing.T) {
		t.Parallel()
		host, rel, ok, err := resolveMountedPath(spec, "/workspace")
		if err != nil || !ok {
			t.Fatal(err)
		}
		if host != "/host/w" || rel != "." {
			t.Fatalf("got host=%q rel=%q", host, rel)
		}
	})

	t.Run("no mount", func(t *testing.T) {
		t.Parallel()
		_, _, ok, err := resolveMountedPath(spec, "/etc/passwd")
		if err != nil || ok {
			t.Fatalf("err=%v ok=%v", err, ok)
		}
	})

	t.Run("non-absolute rejected", func(t *testing.T) {
		t.Parallel()
		_, _, ok, err := resolveMountedPath(spec, "relative")
		if err == nil || ok {
			t.Fatalf("err=%v ok=%v", err, ok)
		}
	})

	t.Run("traversal cleaned before match", func(t *testing.T) {
		t.Parallel()
		_, _, ok, err := resolveMountedPath(spec, "/workspace/foo/../../../etc/passwd")
		if err != nil || ok {
			t.Fatalf("should not match /workspace, err=%v ok=%v", err, ok)
		}
	})
}

func TestPathWithinHostMount(t *testing.T) {
	t.Parallel()
	if !pathWithinHostMount("/host/w", "/host/w/sub") {
		t.Fatal("expected under")
	}
	if pathWithinHostMount("/host/w", "/other/x") {
		t.Fatal("expected not under")
	}
	if !pathWithinHostMount("/host/w", "/host/w") {
		t.Fatal("root")
	}
}
