package shellsteps

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

type fakeEnv struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]int // command -> exit code
}

func (f *fakeEnv) Key() string { return "fake" }
func (f *fakeEnv) Ref() string { return "fake" }
func (f *fakeEnv) Spec() pod.Spec {
	return pod.Spec{}
}
func (f *fakeEnv) Status() pod.Status { return pod.StatusActive }
func (f *fakeEnv) Disconnect() error                { return nil }

func (f *fakeEnv) Exec(_ context.Context, command []string, _ string) (pod.ExecResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := command[len(command)-1]
	f.calls = append(f.calls, cmd)
	if code, ok := f.fail[cmd]; ok {
		return pod.ExecResult{ExitCode: code, Stderr: "fail"}, nil
	}
	return pod.ExecResult{Stdout: cmd + "\n"}, nil
}

func TestExecute_SETAndRun(t *testing.T) {
	env := &fakeEnv{}
	uc := &UseCase{}
	script := naokifile.Script{
		{Kind: naokifile.ActionSet, Set: "CI=true"},
		{Kind: naokifile.ActionRun, Run: "echo ${CI}"},
	}
	_, err := uc.Execute(context.Background(), Command{
		Pod: env,
		WorkingDir:  "/w",
		Script:      script,
		EnvValues:   map[string]string{"CI": "ignored"},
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
		Pod:  env,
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
		Pod: env,
		WorkingDir:  "/w",
		Script:      script,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ExitCode != 1 {
		t.Fatalf("exit: %d", resp.ExitCode)
	}
}

func TestExecute_RedactsSecretsInLogs(t *testing.T) {
	env := &fakeEnv{}
	var logged string
	uc := &UseCase{}
	_, err := uc.Execute(context.Background(), Command{
		Pod:  env,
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
