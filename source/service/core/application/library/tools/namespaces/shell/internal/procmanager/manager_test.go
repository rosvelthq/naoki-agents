package procmanager_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/library/tools/namespaces/shell/internal/procmanager"
	"naokiagents/service/core/ports/output"
)

type fakeEnv struct {
	mu   sync.Mutex
	fs   map[string]string // path -> content
	pids map[int]bool
	next int
}

func newFake() *fakeEnv {
	return &fakeEnv{fs: map[string]string{}, pids: map[int]bool{}, next: 1000}
}

func (e *fakeEnv) Name() string                     { return "fake" }
func (e *fakeEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *fakeEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *fakeEnv) Disconnect() error                { return nil }

func (e *fakeEnv) Exec(_ context.Context, command []string, _ string) (output.ExecResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(command) < 3 || command[0] != "sh" || command[1] != "-c" {
		return output.ExecResult{ExitCode: 1, Stderr: "expected sh -c"}, nil
	}
	script := command[2]

	switch {
	case strings.Contains(script, "mkdir -p") && strings.Contains(script, "meta.json"):
		// prepare: extract dir from mkdir -p 'DIR'
		dir := between(script, "mkdir -p '", "'")
		e.fs[dir+"/meta.json"] = between(script, "printf '%s' '", "' >")
		e.fs[dir+"/started_at"] = "2026-07-10T00:00:00Z"
		return output.ExecResult{ExitCode: 0}, nil

	case strings.Contains(script, "setsid sh -c"):
		e.next++
		pid := e.next
		e.pids[pid] = true
		// Child writes pid file; also seed logs for the new id under RootDir.
		id := ""
		if i := strings.Index(script, procmanager.RootDir+"/"); i >= 0 {
			rest := script[i+len(procmanager.RootDir)+1:]
			id = strings.FieldsFunc(rest, func(r rune) bool {
				return r == '/' || r == '\'' || r == '"' || r == ' ' || r == '\n'
			})[0]
		}
		if id != "" {
			base := procmanager.RootDir + "/" + id
			e.fs[base+"/pid"] = fmt.Sprintf("%d", pid)
			e.fs[base+"/stdout.log"] = "ready\n"
			e.fs[base+"/stderr.log"] = ""
		}
		return output.ExecResult{ExitCode: 0, Stdout: fmt.Sprintf("%d\n", pid)}, nil

	case strings.Contains(script, "printf '%s'") && strings.Contains(script, "meta.json"):
		path := between(script, "> '", "'")
		if path == "" {
			path = lastQuoted(script)
		}
		content := between(script, "printf '%s' '", "' >")
		if path != "" {
			e.fs[path] = content
		}
		return output.ExecResult{ExitCode: 0}, nil

	case strings.Contains(script, "kill -TERM"):
		for pid := range e.pids {
			delete(e.pids, pid)
		}
		return output.ExecResult{ExitCode: 0}, nil

	case strings.Contains(script, "kill -0"):
		var pid int
		fmt.Sscanf(script, "kill -0 %d", &pid)
		if e.pids[pid] {
			return output.ExecResult{ExitCode: 0, Stdout: "alive\n"}, nil
		}
		return output.ExecResult{ExitCode: 0, Stdout: "dead\n"}, nil

	case strings.Contains(script, "tail -c") || strings.Contains(script, "tail -n"):
		path := lastQuoted(script)
		return output.ExecResult{ExitCode: 0, Stdout: e.fs[path]}, nil

	case strings.Contains(script, "ls -1"):
		var ids []string
		prefix := procmanager.RootDir + "/"
		for k := range e.fs {
			if strings.HasPrefix(k, prefix) && strings.HasSuffix(k, "/meta.json") {
				id := strings.TrimPrefix(strings.TrimSuffix(k, "/meta.json"), prefix)
				ids = append(ids, id)
			}
		}
		return output.ExecResult{ExitCode: 0, Stdout: strings.Join(ids, "\n")}, nil

	case strings.Contains(script, "cat ") && strings.Contains(script, "meta.json"):
		path := between(script, "cat '", "'")
		return output.ExecResult{ExitCode: 0, Stdout: e.fs[path]}, nil

	case strings.Contains(script, "ss -lntp") || strings.Contains(script, "netstat"):
		return output.ExecResult{ExitCode: 0, Stdout: "tcp\t8080\t1001\tnext-server\n"}, nil
	}

	return output.ExecResult{ExitCode: 0, Stdout: script}, nil
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	s = s[i+len(a):]
	j := strings.Index(s, b)
	if j < 0 {
		return s
	}
	return s[:j]
}

func lastQuoted(s string) string {
	// find last 'path'
	parts := strings.Split(s, "'")
	if len(parts) >= 2 {
		return parts[len(parts)-2]
	}
	return ""
}

func TestStartListLogsStop(t *testing.T) {
	t.Parallel()
	env := newFake()
	ctx := context.Background()

	started, err := procmanager.Start(ctx, env, procmanager.StartOpts{
		Command: "npm run dev",
		Cwd:     "/workspace",
		Name:    "next",
		Settle:  5 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !started.OK {
		t.Fatalf("start not ok: %+v", started)
	}
	if started.Process.ID == "" || started.Process.PID == 0 {
		t.Fatalf("missing id/pid: %+v", started.Process)
	}
	if len(started.Listeners) != 1 || started.Listeners[0].Port != 8080 {
		t.Fatalf("listeners=%+v", started.Listeners)
	}

	listed, err := procmanager.List(ctx, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Processes) != 1 || listed.Processes[0].Status != procmanager.StatusRunning {
		t.Fatalf("list=%+v", listed)
	}

	logs, err := procmanager.Logs(ctx, env, started.Process.ID, 20)
	if err != nil {
		t.Fatal(err)
	}
	if !logs.OK || !strings.Contains(logs.Stdout, "ready") {
		t.Fatalf("logs=%+v", logs)
	}

	stopped, err := procmanager.Stop(ctx, env, started.Process.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !stopped.OK || stopped.Status != procmanager.StatusExited {
		t.Fatalf("stop=%+v", stopped)
	}
}

func TestStart_BindFailure(t *testing.T) {
	t.Parallel()
	env := newFake()
	// Override setsid handler via injecting stderr after start — simpler: custom env
	env2 := &failBindEnv{fakeEnv: newFake()}
	ctx := context.Background()
	res, err := procmanager.Start(ctx, env2, procmanager.StartOpts{
		Command: "npm run dev",
		Settle:  5 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("expected failure on EADDRINUSE, got %+v", res)
	}
	if res.Process.Status != procmanager.StatusExited {
		t.Fatalf("status=%s", res.Process.Status)
	}
	_ = env
}

type failBindEnv struct{ *fakeEnv }

func (e *failBindEnv) Exec(ctx context.Context, command []string, wd string) (output.ExecResult, error) {
	res, err := e.fakeEnv.Exec(ctx, command, wd)
	if err != nil {
		return res, err
	}
	if len(command) >= 3 && strings.Contains(command[2], "tail -c") && strings.Contains(command[2], "stderr.log") {
		return output.ExecResult{ExitCode: 0, Stdout: "Error: listen EADDRINUSE: address already in use 0.0.0.0:3000"}, nil
	}
	return res, nil
}

func TestStartResultJSONShape(t *testing.T) {
	t.Parallel()
	env := newFake()
	res, err := procmanager.Start(context.Background(), env, procmanager.StartOpts{
		Command: "sleep 1",
		Settle:  5 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ok", "process", "hint"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("missing %s in %s", key, string(b))
		}
	}
}
