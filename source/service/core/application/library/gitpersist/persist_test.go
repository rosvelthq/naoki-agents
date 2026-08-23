package gitpersist

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

type scriptedEnv struct {
	calls [][]string
	// keyed by joined command prefix match
	responses map[string]output.ExecResult
}

func (e *scriptedEnv) Name() string                     { return "ws" }
func (e *scriptedEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *scriptedEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *scriptedEnv) Disconnect() error                { return nil }

func (e *scriptedEnv) Exec(_ context.Context, command []string, _ string) (output.ExecResult, error) {
	e.calls = append(e.calls, append([]string{}, command...))
	key := strings.Join(command, " ")
	for prefix, res := range e.responses {
		if key == prefix || strings.HasPrefix(key, prefix) {
			return res, nil
		}
	}
	return output.ExecResult{ExitCode: 1, Stderr: "unexpected: " + key}, nil
}

// inspectKey matches the single read-phase command.
const inspectKey = "sh -c"

func inspectOut(branch, head string, dirty, ahead bool) output.ExecResult {
	return output.ExecResult{ExitCode: 0, Stdout: fmt.Sprintf(
		"REPO=true\nBRANCH=%s\nHEAD=%s\nDIRTY=%t\nAHEAD=%t\n", branch, head, dirty, ahead,
	)}
}

func execCount(env *scriptedEnv) int { return len(env.calls) }

func TestNeedsPersist(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey: inspectOut("naoki/exec/1", "abc", true, false),
	}}
	needed, detail, err := NeedsPersist(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if !needed || detail == "" {
		t.Fatalf("needed=%v detail=%q", needed, detail)
	}

	env2 := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey: inspectOut("naoki/exec/1", "abc", false, false),
	}}
	needed, _, err = NeedsPersist(context.Background(), env2)
	if err != nil {
		t.Fatal(err)
	}
	if needed {
		t.Fatal("clean in-sync must not need persist")
	}
}

func TestPersist_NotARepo(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey: {ExitCode: 0, Stdout: "REPO=false\n"},
	}}
	res, err := Persist(context.Background(), env, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Repo || res.Skipped == "" {
		t.Fatalf("res = %+v", res)
	}
}

func TestPersist_CleanInSync(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey: inspectOut("naoki/exec/1", "abc", false, false),
	}}
	res, err := Persist(context.Background(), env, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Committed || res.Pushed || !res.Repo {
		t.Fatalf("res = %+v", res)
	}
	if res.HeadSHA != "abc" {
		t.Fatalf("head = %q", res.HeadSHA)
	}
	// Teardown blocks on this path, and every Exec is a slow ECS Exec session.
	if got := execCount(env); got != 1 {
		t.Fatalf("clean in-sync must read state in one exec, got %d: %v", got, env.calls)
	}
}

func TestPersist_DirtyForcePush(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey:                             inspectOut("naoki/exec/1", "abc", true, false),
		"git -C /workspace status --porcelain": {ExitCode: 0, Stdout: " M src/main.go\n"},
		"git -C /workspace add -A":             {ExitCode: 0},
		"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m": {ExitCode: 0},
		"git -C /workspace push --force --set-upstream origin HEAD:naoki/exec/1":           {ExitCode: 0},
		"git -C /workspace rev-parse HEAD": {ExitCode: 0, Stdout: "def\n"},
	}}
	res, err := Persist(context.Background(), env, Options{
		Message: DefaultEmergencyMessage,
		Force:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Dirty || !res.Committed || !res.Pushed || res.HeadSHA != "def" {
		t.Fatalf("res = %+v", res)
	}
	var sawForce bool
	for _, c := range env.calls {
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "push --force") {
			sawForce = true
		}
		if strings.Contains(joined, "push") && strings.Contains(joined, "--force-with-lease") {
			t.Fatalf("must not use --force-with-lease: %s", joined)
		}
	}
	if !sawForce {
		t.Fatal("expected force push")
	}
}

func TestPersist_RefreshesRemoteBeforePush(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey:                             inspectOut("naoki/exec/1", "abc", true, false),
		"git -C /workspace status --porcelain": {ExitCode: 0, Stdout: " M src/main.go\n"},
		"git -C /workspace add -A":             {ExitCode: 0},
		"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m": {ExitCode: 0},
		"git -C /workspace remote set-url origin https://x-access-token:fresh@github.com/o/r.git": {ExitCode: 0},
		"git -C /workspace push --force --set-upstream origin HEAD:naoki/exec/1":                  {ExitCode: 0},
		"git -C /workspace rev-parse HEAD": {ExitCode: 0, Stdout: "def\n"},
	}}
	var refreshCalls int
	res, err := Persist(context.Background(), env, Options{
		Message: DefaultEmergencyMessage,
		Force:   true,
		RefreshRemoteURL: func(context.Context) (string, error) {
			refreshCalls++
			return "https://x-access-token:fresh@github.com/o/r.git", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if refreshCalls != 1 {
		t.Fatalf("refreshCalls=%d", refreshCalls)
	}
	if !res.Pushed {
		t.Fatalf("res = %+v", res)
	}
	var sawSetURL bool
	for _, c := range env.calls {
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "remote set-url origin") && strings.Contains(joined, "fresh@") {
			sawSetURL = true
		}
	}
	if !sawSetURL {
		t.Fatalf("expected remote set-url before push; calls=%v", env.calls)
	}
}


// A commit must be pushed even when the snapshot was taken before it existed.
func TestPersist_DirtyNotAheadStillPushes(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey:                             inspectOut("naoki/exec/1", "abc", true, false),
		"git -C /workspace status --porcelain": {ExitCode: 0, Stdout: " M src/main.go\n"},
		"git -C /workspace add -A":             {ExitCode: 0},
		"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m": {ExitCode: 0},
		"git -C /workspace push --force --set-upstream origin HEAD:naoki/exec/1":           {ExitCode: 0},
		"git -C /workspace rev-parse HEAD": {ExitCode: 0, Stdout: "def\n"},
	}}
	res, err := Persist(context.Background(), env, Options{Force: true, Message: "msg"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pushed {
		t.Fatalf("res = %+v", res)
	}
}

// Clean tree with unpushed commits: nothing to commit, but the branch must go out.
func TestPersist_CleanButAheadPushes(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey: inspectOut("naoki/exec/1", "abc", false, true),
		"git -C /workspace push --force --set-upstream origin HEAD:naoki/exec/1": {ExitCode: 0},
		"git -C /workspace rev-parse HEAD":                                       {ExitCode: 0, Stdout: "abc\n"},
	}}
	res, err := Persist(context.Background(), env, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Committed || !res.Pushed {
		t.Fatalf("res = %+v", res)
	}
}

func TestPersist_ProtectedMainCreatesEmergencyBranch(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey:                             inspectOut("main", "abc", true, true),
		"git -C /workspace status --porcelain": {ExitCode: 0, Stdout: " M src/main.go\n"},
		"git -C /workspace checkout -B":        {ExitCode: 0},
		"git -C /workspace add -A":             {ExitCode: 0},
		"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m": {ExitCode: 0},
		"git -C /workspace push --force --set-upstream origin HEAD:":                       {ExitCode: 0},
		"git -C /workspace rev-parse HEAD":                                                 {ExitCode: 0, Stdout: "ghi\n"},
	}}
	res, err := Persist(context.Background(), env, Options{Force: true, Message: "msg"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.Branch, "naoki/emergency-persist/") {
		t.Fatalf("branch = %q", res.Branch)
	}
	if !res.Committed || !res.Pushed {
		t.Fatalf("res = %+v", res)
	}
}

func TestPersist_DirtySecretsRefused(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey:                             inspectOut("naoki/exec/1", "abc", true, false),
		"git -C /workspace status --porcelain": {ExitCode: 0, Stdout: "?? .env\n"},
	}}
	res, err := Persist(context.Background(), env, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Committed || res.Pushed {
		t.Fatalf("must not persist secrets: %+v", res)
	}
	if !strings.Contains(res.Skipped, "secret-like") {
		t.Fatalf("skipped = %q", res.Skipped)
	}
	for _, c := range env.calls {
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "add") || strings.Contains(joined, "push") {
			t.Fatalf("must not add/push when secrets present: %s", joined)
		}
	}
}

func TestPersist_CleanProtectedMainSkips(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey: inspectOut("main", "abc", false, false),
	}}
	res, err := Persist(context.Background(), env, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Committed || res.Pushed || res.Skipped == "" {
		t.Fatalf("res = %+v", res)
	}
	for _, c := range env.calls {
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "checkout") || strings.Contains(joined, "push") {
			t.Fatalf("must not checkout/push on clean protected branch: %s", joined)
		}
	}
}

func TestInspect_ParsesSnapshot(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		inspectKey: inspectOut("feat/x", "deadbeef", true, false),
	}}
	snap, err := inspect(context.Background(), env, "/workspace")
	if err != nil {
		t.Fatal(err)
	}
	if !snap.repo || snap.branch != "feat/x" || snap.headSHA != "deadbeef" || !snap.dirty || snap.ahead {
		t.Fatalf("snap = %+v", snap)
	}
}
