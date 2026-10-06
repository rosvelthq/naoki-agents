package shellsteps

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"naokiagents/service/core/application/unit"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type fakeEnv struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]int // command -> exit code
}

func (f *fakeEnv) Key() string       { return "fake" }
func (f *fakeEnv) Ref() string       { return "fake" }
func (f *fakeEnv) Disconnect() error { return nil }

func (f *fakeEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := command[len(command)-1]
	f.calls = append(f.calls, cmd)
	if code, ok := f.fail[cmd]; ok {
		return unit.Result{ExitCode: code, Stderr: "fail"}, nil
	}
	return unit.Result{Stdout: cmd + "\n"}, nil
}

func TestExecute_SETAndRun(t *testing.T) {
	env := &fakeEnv{}
	uc := &UseCase{}
	script := naokifile.Script{
		{Kind: naokifile.ActionSet, Set: "CI=true"},
		{Kind: naokifile.ActionRun, Run: "echo ${CI}"},
	}
	_, err := uc.Execute(context.Background(), Command{
		Pod:        env,
		WorkingDir: "/w",
		Script:     script,
		EnvValues:  map[string]string{"CI": "ignored"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(env.calls) != 1 || env.calls[0] != "echo true" {
		t.Fatalf("calls: %#v", env.calls)
	}
}

func TestExecute_IntegrationSecretRemainsAnEnvironmentReference(t *testing.T) {
	env := &fakeEnv{}
	uc := &UseCase{}
	_, err := uc.Execute(context.Background(), Command{
		Pod:          env,
		WorkingDir:   "/w",
		Script:       naokifile.Script{{Kind: naokifile.ActionRun, Run: "echo ${int.backend.secret-key}"}},
		SecretValues: map[string]string{"INT__BACKEND__SECRET_KEY": "must-not-enter-command"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(env.calls) != 1 || env.calls[0] != "echo ${INT__BACKEND__SECRET_KEY}" {
		t.Fatalf("calls: %#v", env.calls)
	}
}

func TestExecute_ParallelCancelOnFailure(t *testing.T) {
	env := &fakeEnv{fail: map[string]int{"exit 1": 1}}
	uc := &UseCase{}
	script := naokifile.Script{
		{Kind: naokifile.ActionParallel, Label: "p", Actions: []naokifile.Action{
			{Kind: naokifile.ActionRun, Run: "echo ok"},
			{Kind: naokifile.ActionRun, Run: "exit 1"},
		}},
	}
	resp, err := uc.Execute(context.Background(), Command{
		Pod:        env,
		WorkingDir: "/w",
		Script:     script,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ExitCode != 1 {
		t.Fatalf("exit: %d", resp.ExitCode)
	}
	if resp.FailedStep == 0 || resp.FailedCommand != "exit 1" {
		t.Fatalf("failure detail: %+v", resp)
	}
}

func TestExecute_FailureCarriesOneBasedStepAndTruncatedCommand(t *testing.T) {
	long := strings.Repeat("x", 350)
	env := &fakeEnv{fail: map[string]int{long: 9}}
	resp, err := (&UseCase{}).Execute(context.Background(), Command{
		Pod: env, WorkingDir: "/w",
		Script: naokifile.Script{
			{Kind: naokifile.ActionRun, Run: "true"},
			{Kind: naokifile.ActionRun, Run: long},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.FailedStep != 2 || []rune(resp.FailedCommand)[299] != '…' || len([]rune(resp.FailedCommand)) != 300 {
		t.Fatalf("failure detail: step=%d command runes=%d tail=%q", resp.FailedStep, len([]rune(resp.FailedCommand)), resp.FailedCommand[295:])
	}
}

func TestExecute_RedactsSecretsInLogs(t *testing.T) {
	env := &fakeEnv{}
	var logged string
	uc := &UseCase{}
	_, err := uc.Execute(context.Background(), Command{
		Pod:          env,
		WorkingDir:   "/w",
		Script:       naokifile.Script{{Kind: naokifile.ActionRun, Run: "echo secret-token"}},
		SecretValues: map[string]string{"secret-token": "secret-token"},
		Logger:       &captureLogger{out: &logged},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logged, "secret-token") {
		t.Fatalf("secret leaked in log: %s", logged)
	}
}

type captureLogger struct {
	out *string
}

func (c *captureLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return c }
func (c *captureLogger) Log(w domainlog.Writable) {
	if c.out == nil {
		return
	}
	if d, ok := w.(domainlog.Debug); ok {
		if v, ok := d.Context["fields"]["output"]; ok {
			*c.out = fmt.Sprint(v)
		}
	}
}
