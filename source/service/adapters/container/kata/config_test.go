package kata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfig_withDefaults(t *testing.T) {
	t.Run("fills empty fields", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "")
		c := (Config{}).withDefaults()
		if c.Address != DefaultSocketPath {
			t.Fatalf("Address: got %q want %q", c.Address, DefaultSocketPath)
		}
		if c.Namespace != DefaultNamespace {
			t.Fatalf("Namespace: got %q", c.Namespace)
		}
		if c.Snapshotter != defaultSnapshotter {
			t.Fatalf("Snapshotter: got %q", c.Snapshotter)
		}
		if c.RuntimeName != defaultRuntimeName {
			t.Fatalf("RuntimeName: got %q", c.RuntimeName)
		}
		if c.LogsDir == "" {
			t.Fatal("LogsDir empty")
		}
	})

	t.Run("NAOKI_CONTAINERD_ADDRESS when Address empty", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "/tmp/from-env.sock")
		c := (Config{}).withDefaults()
		if c.Address != "/tmp/from-env.sock" {
			t.Fatalf("Address: got %q", c.Address)
		}
	})

	t.Run("explicit Address overrides env", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "/tmp/ignored.sock")
		c := (Config{Address: "/explicit.sock"}).withDefaults()
		if c.Address != "/explicit.sock" {
			t.Fatalf("Address: got %q", c.Address)
		}
	})

	t.Run("non-empty fields preserved", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "")
		c := (Config{
			Address:     "/a.sock",
			Namespace:   "ns1",
			Snapshotter: "native",
			RuntimeName: "io.containerd.runc.v2",
			LogsDir:     "/logs/here",
		}).withDefaults()
		if c.Address != "/a.sock" || c.Namespace != "ns1" || c.Snapshotter != "native" ||
			c.RuntimeName != "io.containerd.runc.v2" || c.LogsDir != "/logs/here" {
			t.Fatalf("unexpected config: %+v", c)
		}
	})

	t.Run("default LogsDir under home", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "")
		t.Setenv("NAOKI_KATA_LOGS_DIR", "")
		c := (Config{}).withDefaults()
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			// Fallback path: when no home, we drop back to temp.
			wantSuffix := filepath.Join(os.TempDir(), "naoki-kata-logs")
			if c.LogsDir != wantSuffix {
				t.Fatalf("LogsDir: got %q want %q", c.LogsDir, wantSuffix)
			}
			return
		}
		want := filepath.Join(home, ".naoki", "kata-logs")
		if c.LogsDir != want {
			t.Fatalf("LogsDir: got %q want %q", c.LogsDir, want)
		}
	})

	t.Run("NAOKI_KATA_LOGS_DIR override wins over default", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "")
		t.Setenv("NAOKI_KATA_LOGS_DIR", "/custom/kata/logs")
		c := (Config{}).withDefaults()
		if c.LogsDir != "/custom/kata/logs" {
			t.Fatalf("LogsDir: got %q want %q", c.LogsDir, "/custom/kata/logs")
		}
	})

	t.Run("default TargetPlatform", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "")
		t.Setenv(envContainerPlatform, "")
		c := (Config{}).withDefaults()
		if c.TargetPlatform == "" {
			t.Fatal("TargetPlatform empty")
		}
	})

	t.Run("NAOKI_CONTAINER_PLATFORM override", func(t *testing.T) {
		t.Setenv(envContainerdAddress, "")
		t.Setenv(envContainerPlatform, "linux/amd64")
		c := (Config{}).withDefaults()
		if c.TargetPlatform != "linux/amd64" {
			t.Fatalf("got %q", c.TargetPlatform)
		}
	})
}
