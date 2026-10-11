package docker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

// TestZeroConfigEnvAlive proves the Cursor-style "no Dockerfile / no NAOKIFILE"
// path against a live Docker daemon: it boots a lightweight base image, bind
// mounts a plain repo, runs setup + a dev server inside it, publishes the port
// to the host, and reaches the running app. It also execs into the running
// environment the way an agent tool would. No DB, no worker, no NAOKIFILE.
//
// Manual only, gated on env vars so `go test ./...` skips it:
//
//	NAOKI_ENGINE_PROOF=1 \
//	NAOKI_ZEROCONFIG_REPO=/abs/path/to/zeroconfig-sample \
//	go test -run TestZeroConfigEnvAlive -v ./...
func TestZeroConfigEnvAlive(t *testing.T) {
	if os.Getenv("NAOKI_ENGINE_PROOF") == "" {
		t.Skip("set NAOKI_ENGINE_PROOF=1 to run the live zero-config environment proof")
	}
	repo := os.Getenv("NAOKI_ZEROCONFIG_REPO")
	if repo == "" {
		t.Skip("set NAOKI_ZEROCONFIG_REPO to the sample repo path")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()

	provider, err := NewProvider(ctx, Config{})
	if err != nil {
		t.Fatalf("dial docker: %v", err)
	}
	defer func() { _ = provider.Close() }()

	group := provider.NewGroup()
	defer func() { _ = group.Disconnect() }()

	var jb [6]byte
	_, _ = rand.Read(jb[:])
	jobID := hex.EncodeToString(jb[:])

	const key = "app"
	const appPort = 8080

	tBoot := time.Now()
	env, err := group.Boot(ctx, key, output.EnvironmentConfig{
		// A universal base image — the repo carries NO image definition.
		Image:       "node:20-alpine",
		Mounts:      []output.Mount{{HostPath: repo, Path: "/workspace"}},
		WorkingDir:  "/workspace",
		NetworkMode: output.NetworkBridge,
		JobID:       jobID,
		Ports:       []output.PortMapping{{HostPort: 0, EnvironmentPort: appPort, Protocol: "tcp"}},
		// Agent-authored-equivalent setup + run, discovered from the repo:
		Command: []string{"/bin/sh", "-c",
			"echo '[setup] node' $(node --version); " +
				"echo '[setup] npm install'; npm install --silent >/dev/null 2>&1 || true; " +
				"echo '[run] starting dev server'; exec node server.js"},
	})
	if err != nil {
		t.Fatalf("BOOT failed (zero-config env is NOT alive): %v", err)
	}
	t.Logf("BOOT ok in %s -> container %s on base node:20-alpine", time.Since(tBoot).Round(time.Millisecond), env.Name())

	// Agent-style introspection of the running environment.
	if r, err := env.Exec(ctx, []string{"node", "--version"}, ""); err == nil {
		t.Logf("EXEC `node --version` -> exit=%d out=%q", r.ExitCode, trimNL(r.Stdout))
	} else {
		t.Fatalf("EXEC node --version failed: %v", err)
	}
	if r, err := env.Exec(ctx, []string{"ls", "/workspace"}, ""); err == nil {
		t.Logf("EXEC `ls /workspace` -> exit=%d out=%q", r.ExitCode, trimNL(r.Stdout))
	}

	addr, err := provider.ContainerReachableAddr(ctx, env.Name(), jobID, appPort)
	if err != nil {
		t.Fatalf("reachable addr failed: %v", err)
	}
	t.Logf("published host addr = %s", addr)

	url := "http://" + addr + "/"
	body, code := getWithRetry(t, ctx, url, 30, 500*time.Millisecond)
	if code != http.StatusOK {
		t.Fatalf("HTTP GET %s never returned 200 (last code %d)", url, code)
	}
	t.Logf("HTTP GET %s -> %d  body=%q", url, code, trimNL(body))
	t.Logf("ZERO-CONFIG ENV ALIVE: a repo with no Dockerfile and no NAOKIFILE booted on a base image, ran, and served over a published port.")
}

func getWithRetry(t *testing.T, ctx context.Context, url string, attempts int, wait time.Duration) (string, int) {
	t.Helper()
	client := &http.Client{Timeout: 3 * time.Second}
	var lastCode int
	for i := 0; i < attempts; i++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := client.Do(req)
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			lastCode = resp.StatusCode
			if resp.StatusCode == http.StatusOK {
				return string(b), resp.StatusCode
			}
		}
		select {
		case <-ctx.Done():
			return "", lastCode
		case <-time.After(wait):
		}
	}
	return "", lastCode
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
