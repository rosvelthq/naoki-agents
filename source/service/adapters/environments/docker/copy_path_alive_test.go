package docker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

// TestCopyPathAlive proves the candidate-environment handoff against a live
// Docker daemon: whatever the agent has in the live environment's working tree
// — committed, uncommitted, ignored, or never seen by git — lands in a second
// environment without going through a remote, a bucket or a shared volume.
//
// It also proves the two properties the handoff depends on. Files the source
// does not have must not survive in the destination (a merge would leave the
// candidate with a tree nobody produced), and file modes must carry (a script
// that arrives without +x turns into a boot failure nobody can explain).
//
// Manual only, gated so `go test ./...` skips it:
//
//	NAOKI_ENGINE_PROOF=1 go test -run TestCopyPathAlive -v ./...
func TestCopyPathAlive(t *testing.T) {
	if os.Getenv("NAOKI_ENGINE_PROOF") == "" {
		t.Skip("set NAOKI_ENGINE_PROOF=1 to run the live container copy proof")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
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

	boot := func(key string) output.Environment {
		t.Helper()
		env, err := group.Boot(ctx, key, output.EnvironmentConfig{
			Image:       "alpine:3.20",
			WorkingDir:  "/workspace",
			NetworkMode: output.NetworkNone,
			JobID:       jobID,
			Command:     []string{"sleep", "600"},
		})
		if err != nil {
			t.Fatalf("boot %s: %v", key, err)
		}
		return env
	}

	live := boot("live")
	candidate := boot("candidate")

	exec := func(env output.Environment, script string) output.ExecResult {
		t.Helper()
		res, err := env.Exec(ctx, []string{"/bin/sh", "-c", script}, "/")
		if err != nil {
			t.Fatalf("exec %q: %v", script, err)
		}
		return res
	}

	// The live environment holds work in every shape that matters: a tracked
	// file, something git would ignore, a nested build output, and an
	// executable.
	exec(live, strings.Join([]string{
		"mkdir -p /workspace/src /workspace/node_modules/.bin",
		"echo tracked > /workspace/src/app.js",
		"echo 'SECRET=1' > /workspace/.env",
		"echo built > /workspace/node_modules/.bin/dep",
		"printf '#!/bin/sh\\necho hi\\n' > /workspace/run.sh",
		"chmod +x /workspace/run.sh",
	}, " && "))

	// The candidate starts from its image's own tree, which must not survive.
	exec(candidate, "mkdir -p /workspace && echo stale > /workspace/leftover.txt")

	start := time.Now()
	if err := provider.CopyPath(ctx, containerRef(t, live), containerRef(t, candidate), "/workspace"); err != nil {
		t.Fatalf("CopyPath: %v", err)
	}
	t.Logf("copied /workspace in %s", time.Since(start).Round(time.Millisecond))

	for _, want := range []struct{ path, content string }{
		{"/workspace/src/app.js", "tracked"},
		{"/workspace/.env", "SECRET=1"},
		{"/workspace/node_modules/.bin/dep", "built"},
	} {
		got := strings.TrimSpace(exec(candidate, "cat "+want.path).Stdout)
		if got != want.content {
			t.Fatalf("%s = %q, want %q", want.path, got, want.content)
		}
	}

	if res := exec(candidate, "test -e /workspace/leftover.txt"); res.ExitCode == 0 {
		t.Fatal("destination kept a file the source does not have; the copy merged instead of replacing")
	}

	if out := strings.TrimSpace(exec(candidate, "/workspace/run.sh").Stdout); out != "hi" {
		t.Fatalf("executable did not survive the copy: %q", out)
	}
}

// containerRef digs out the adapter id the provider-level copy needs. Group
// environments expose it as their name.
func containerRef(t *testing.T, env output.Environment) string {
	t.Helper()
	de, ok := env.(*dockerEnvironment)
	if !ok {
		t.Fatalf("environment is %T, expected a docker environment", env)
	}
	return de.id
}
