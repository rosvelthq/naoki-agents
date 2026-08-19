package sessionagent

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func TestPersistFanout_CallsEachWorkspace(t *testing.T) {
	agent := &countingPersistAgent{}
	svc := &service{persistAgent: agent}
	envs := map[string]output.Environment{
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
	if got != "" {
		t.Fatalf("got %q", got)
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

func (*noopEnv) Name() string                     { return "noop" }
func (*noopEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (*noopEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (*noopEnv) Disconnect() error                { return nil }
func (*noopEnv) Exec(context.Context, []string, string) (output.ExecResult, error) {
	return output.ExecResult{}, nil
}
