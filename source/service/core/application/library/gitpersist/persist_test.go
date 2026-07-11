package gitpersist

import (
	"context"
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

func TestPersist_NotARepo(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		"git -C /workspace rev-parse --is-inside-work-tree": {ExitCode: 128, Stderr: "not a git repo"},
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
		"git -C /workspace rev-parse --is-inside-work-tree":                 {ExitCode: 0, Stdout: "true\n"},
		"git -C /workspace rev-parse --abbrev-ref HEAD":                     {ExitCode: 0, Stdout: "naoki/exec/1\n"},
		"git -C /workspace status --porcelain":                              {ExitCode: 0, Stdout: ""},
		"git -C /workspace rev-parse --abbrev-ref --symbolic-full-name @{u}": {ExitCode: 0, Stdout: "origin/naoki/exec/1\n"},
		"git -C /workspace rev-list --count @{u}..HEAD":                     {ExitCode: 0, Stdout: "0\n"},
		"git -C /workspace rev-parse HEAD":                                  {ExitCode: 0, Stdout: "abc\n"},
	}}
	res, err := Persist(context.Background(), env, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Committed || res.Pushed || !res.Repo {
		t.Fatalf("res = %+v", res)
	}
}

func TestPersist_DirtyForcePush(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		"git -C /workspace rev-parse --is-inside-work-tree":                 {ExitCode: 0, Stdout: "true\n"},
		"git -C /workspace rev-parse --abbrev-ref HEAD":                     {ExitCode: 0, Stdout: "naoki/exec/1\n"},
		"git -C /workspace status --porcelain":                              {ExitCode: 0, Stdout: " M src/app.tsx\n"},
		"git -C /workspace add -A":                                          {ExitCode: 0},
		"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m": {ExitCode: 0},
		"git -C /workspace rev-parse --abbrev-ref --symbolic-full-name @{u}": {ExitCode: 0, Stdout: "origin/naoki/exec/1\n"},
		"git -C /workspace rev-list --count @{u}..HEAD":                     {ExitCode: 0, Stdout: "1\n"},
		"git -C /workspace push --force --set-upstream origin HEAD:naoki/exec/1": {ExitCode: 0},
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

func TestPersist_ProtectedMainCreatesEmergencyBranch(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		"git -C /workspace rev-parse --is-inside-work-tree": {ExitCode: 0, Stdout: "true\n"},
		"git -C /workspace rev-parse --abbrev-ref HEAD":     {ExitCode: 0, Stdout: "main\n"},
		"git -C /workspace status --porcelain":              {ExitCode: 0, Stdout: "?? new.txt\n"},
		"git -C /workspace checkout -B":                     {ExitCode: 0},
		"git -C /workspace add -A":                          {ExitCode: 0},
		"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m": {ExitCode: 0},
		"git -C /workspace rev-parse --abbrev-ref --symbolic-full-name @{u}":               {ExitCode: 128, Stderr: "no upstream"},
		"git -C /workspace push --force --set-upstream origin HEAD:":                      {ExitCode: 0},
		"git -C /workspace rev-parse HEAD":                                                {ExitCode: 0, Stdout: "ghi\n"},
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

func TestPersist_CleanProtectedMainSkips(t *testing.T) {
	env := &scriptedEnv{responses: map[string]output.ExecResult{
		"git -C /workspace rev-parse --is-inside-work-tree": {ExitCode: 0, Stdout: "true\n"},
		"git -C /workspace rev-parse --abbrev-ref HEAD":     {ExitCode: 0, Stdout: "main\n"},
		"git -C /workspace status --porcelain":              {ExitCode: 0, Stdout: ""},
		"git -C /workspace rev-parse HEAD":                  {ExitCode: 0, Stdout: "abc\n"},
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
