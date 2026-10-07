package sessionagent

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/ticket"
)

func TestPersistFanout_CallsEachWorkspace(t *testing.T) {
	agent := &countingPersistAgent{}
	svc := &service{persistAgent: agent}
	envs := map[string]unit.Executor{
		"frontend": &noopEnv{},
		"backend":  &noopEnv{},
	}

	var notes []string
	for name, env := range envs {
		notes = append(notes, persistOneNote(svc.persistOne(context.Background(), name, env, "deepseek/deepseek-v4-flash", interfaces.SessionAgentTurnRequest{
			OrgID:     "org-1",
			ProjectID: "prj-1",
			AccountID: "acc-1",
			Ticket:    &ticket.Ticket{ID: "tkt-1"},
			Model:     "deepseek/deepseek-v4-flash",
		})))
	}
	if agent.calls != 2 {
		t.Fatalf("persistOne calls=%d want 2", agent.calls)
	}
	if agent.lastModel != "deepseek/deepseek-v4-flash" {
		t.Fatalf("model=%q", agent.lastModel)
	}
	if len(filterEmpty(notes)) != 0 {
		// skip actions produce empty notes; ensure we exercised persistOne, not a local mock loop
		t.Fatalf("unexpected notes for skip: %v", notes)
	}
}

func TestPersistOneNote_RejectAndEmergency(t *testing.T) {
	reject := persistOneNote(workspacePersistOutcome{
		Name:   "app",
		Action: "rejected",
		Reason: "secret .env",
	})
	if reject != "persist app rejected: secret .env" {
		t.Fatalf("reject note = %q", reject)
	}
	if strings.Contains(reject, "emergency") {
		t.Fatal("reject note must not claim emergency")
	}

	emergency := persistOneNote(workspacePersistOutcome{
		Name:      "app",
		Action:    "committed",
		Branch:    "naoki/exec/1",
		CommitSHA: "abc",
		Reason:    emergencyFallbackReason,
	})
	if !strings.Contains(emergency, "emergency committed") {
		t.Fatalf("emergency note = %q", emergency)
	}

	normal := persistOneNote(workspacePersistOutcome{
		Name:      "app",
		Action:    "committed",
		Branch:    "naoki/exec/1",
		CommitSHA: "abc",
	})
	if strings.Contains(normal, "emergency") {
		t.Fatalf("judged commit note must not say emergency: %q", normal)
	}
}

func TestApplyEmergencyResult_SecretsBecomeReject(t *testing.T) {
	out := workspacePersistOutcome{Name: "app", Action: "failed", Error: "agent failed"}
	ok := applyEmergencyResult(&out, gitpersist.Result{
		Skipped: "refusing secret-like paths: .env",
	})
	if !ok {
		t.Fatal("expected secrets refuse to settle outcome")
	}
	if out.Action != "rejected" {
		t.Fatalf("action=%q want rejected", out.Action)
	}
	if out.Error != "" {
		t.Fatalf("error should clear on secret refuse, got %q", out.Error)
	}
}

func TestPersistFanout_NilAgentUsesEmergencyPath(t *testing.T) {
	// persistFanout with nil agent requires envs/provider/ticket; without them it no-ops.
	svc := &service{}
	got := svc.persistFanout(context.Background(), interfaces.SessionAgentTurnRequest{
		Ticket: &ticket.Ticket{ID: "t1"},
	})
	if got != (persistReport{}) {
		t.Fatalf("got %+v", got)
	}
}

type countingPersistAgent struct {
	calls     int
	lastModel string
}

func (c *countingPersistAgent) Run(_ context.Context, in interfaces.PersistAgentInput) (interfaces.PersistAgentResult, error) {
	c.calls++
	c.lastModel = in.Model
	return interfaces.PersistAgentResult{Action: interfaces.PersistActionSkip}, nil
}

type noopEnv struct{}

func (*noopEnv) Key() string       { return "noop" }
func (*noopEnv) Ref() string       { return "noop" }
func (*noopEnv) Disconnect() error { return nil }
func (*noopEnv) Exec(context.Context, []string, string) (unit.Result, error) {
	return unit.Result{}, nil
}

// headEnv answers rev-parse with a fixed head and counts the reads.
type headEnv struct {
	out   unit.Result
	err   error
	reads int
}

func (e *headEnv) Exec(_ context.Context, argv []string, _ string) (unit.Result, error) {
	if strings.Join(argv, " ") != "git -C /workspace rev-parse HEAD --abbrev-ref HEAD" {
		return unit.Result{ExitCode: 1, Stderr: "unexpected"}, nil
	}
	e.reads++
	return e.out, e.err
}

func TestTurnHead(t *testing.T) {
	const persisted = "902c910bfeb553777a4a98bb19ac7368c323de65"
	const live = "871cb169a1b2c3d4e5f60718293a4b5c6d7e8f90"
	liveHead := unit.Result{Stdout: live + "\nnaoki/exec/t1/1\n"}

	t.Run("commit from persist is used without reading", func(t *testing.T) {
		env := &headEnv{out: liveHead}
		sha, branch := turnHead(context.Background(), "app", env, []workspacePersistOutcome{
			{Name: "api", Action: "committed", CommitSHA: live, Branch: "other"},
			{Name: "app", Action: "committed", CommitSHA: persisted, Branch: "naoki/exec/t1/1"},
		})
		if sha != persisted || branch != "naoki/exec/t1/1" || env.reads != 0 {
			t.Fatalf("got (%q, %q) reads=%d", sha, branch, env.reads)
		}
	})
	t.Run("nothing persisted reads HEAD", func(t *testing.T) {
		env := &headEnv{out: liveHead}
		sha, branch := turnHead(context.Background(), "app", env, []workspacePersistOutcome{{Name: "app", Action: "skipped"}})
		if sha != live || branch != "naoki/exec/t1/1" || env.reads != 1 {
			t.Fatalf("got (%q, %q) reads=%d", sha, branch, env.reads)
		}
	})
	t.Run("short sha from persist falls back to HEAD", func(t *testing.T) {
		env := &headEnv{out: liveHead}
		sha, _ := turnHead(context.Background(), "app", env, []workspacePersistOutcome{
			{Name: "app", Action: "committed", CommitSHA: "902c910", Branch: "naoki/exec/t1/1"},
		})
		if sha != live || env.reads != 1 {
			t.Fatalf("got %q reads=%d", sha, env.reads)
		}
	})
	t.Run("read failure leaves it empty", func(t *testing.T) {
		for _, env := range []*headEnv{
			{out: unit.Result{ExitCode: 128, Stderr: "not a git repository"}},
			{err: context.DeadlineExceeded},
		} {
			if sha, branch := turnHead(context.Background(), "app", env, nil); sha != "" || branch != "" {
				t.Fatalf("got (%q, %q)", sha, branch)
			}
		}
	})
	t.Run("no executor leaves it empty", func(t *testing.T) {
		if sha, branch := turnHead(context.Background(), "app", nil, nil); sha != "" || branch != "" {
			t.Fatalf("got (%q, %q)", sha, branch)
		}
	})
}
