package microvm

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

func TestSmokeLocalNodeAgent(t *testing.T) {
	if os.Getenv("NAOKI_MICROVM_SMOKE") != "1" {
		t.Skip("set NAOKI_MICROVM_SMOKE=1 to run against the local nknode")
	}
	nodeURL := os.Getenv("NAOKI_MICROVM_NODE_URL")
	if nodeURL == "" {
		nodeURL = "http://127.0.0.1:8090"
	}
	image := os.Getenv("NAOKI_MICROVM_SMOKE_IMAGE")
	if image == "" {
		image = "127.0.0.1:11032/naoki/dev/naoki-build:spike"
	}
	projectID := smokeProjectID(t)

	provider, err := NewProvider(Config{
		NodeURL:          nodeURL,
		PollInterval:     2 * time.Second,
		ProvisionTimeout: 10 * time.Minute,
		DeleteTimeout:    3 * time.Minute,
		TTLMinutes:       30,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := provider.NewGroup()
	cleaned := false
	defer func() {
		if !cleaned {
			_ = group.Disconnect()
		}
	}()

	env, err := group.Boot(context.Background(), "smoke", output.EnvironmentConfig{
		Image:       image,
		NetworkMode: output.NetworkBridge,
		JobID:       projectID,
		Resources: output.ResourceLimits{
			CPUCores:    1,
			MemoryBytes: 512 * 1024 * 1024,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if env.Status() != output.EnvironmentActive {
		t.Fatalf("environment status = %s", env.Status())
	}
	containerRef := env.Name()
	execCtx, cancelExec := context.WithTimeout(context.Background(), time.Minute)
	result, err := provider.ExecContainer(
		execCtx,
		containerRef,
		[]string{
			"sh",
			"-c",
			"printf naoki-real-stdout; printf naoki-real-stderr >&2; exit 7",
		},
		"/",
	)
	cancelExec()
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 7 ||
		result.Stdout != "naoki-real-stdout" ||
		result.Stderr != "naoki-real-stderr" {
		t.Fatalf("ExecContainer result = %+v", result)
	}
	execCtx2, cancelExec2 := context.WithTimeout(context.Background(), time.Minute)
	result, err = env.Exec(
		execCtx2,
		[]string{
			"sh",
			"-c",
			"printf naoki-real-stdout; printf naoki-real-stderr >&2; exit 7",
		},
		"/",
	)
	cancelExec2()
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 7 ||
		result.Stdout != "naoki-real-stdout" ||
		result.Stderr != "naoki-real-stderr" {
		t.Fatalf("Exec result = %+v", result)
	}
	if err := group.Disconnect(); err != nil {
		t.Fatal(err)
	}
	cleaned = true
	if env.Status() != output.EnvironmentDisconnected {
		t.Fatalf("environment status after disconnect = %s", env.Status())
	}
}

func smokeProjectID(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		value[0:4],
		value[4:6],
		value[6:8],
		value[8:10],
		value[10:16],
	)
}
