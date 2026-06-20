package library

import (
	"context"
	"strings"
	"sync"
	"testing"

	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

type seqEnv struct {
	mu    sync.Mutex
	calls int
	resps []output.ExecResult
}

func (e *seqEnv) Name() string                     { return "seq" }
func (e *seqEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *seqEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *seqEnv) Disconnect() error                { return nil }

func (e *seqEnv) Exec(_ context.Context, _ []string, _ string) (output.ExecResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	i := e.calls
	e.calls++
	if i < len(e.resps) {
		return e.resps[i], nil
	}
	return output.ExecResult{ExitCode: 0}, nil
}

func TestCheckoutBranch_FreshBranch(t *testing.T) {
	env := &seqEnv{resps: []output.ExecResult{{ExitCode: 0}}}
	if err := CheckoutBranch(context.Background(), env, "acme/repo", "naoki/exec/t-1/1"); err != nil {
		t.Fatalf("CheckoutBranch: %v", err)
	}
	if env.calls != 1 {
		t.Errorf("Exec calls = %d, want 1", env.calls)
	}
}

func TestCheckoutBranch_ExistingRemoteBranch(t *testing.T) {
	env := &seqEnv{resps: []output.ExecResult{
		{ExitCode: 128, Stderr: "fatal: branch exists"},
		{ExitCode: 0},
		{ExitCode: 0},
	}}
	if err := CheckoutBranch(context.Background(), env, "acme/repo", "naoki/exec/t-1/1"); err != nil {
		t.Fatalf("CheckoutBranch: %v", err)
	}
	if env.calls != 3 {
		t.Errorf("Exec calls = %d, want 3", env.calls)
	}
}

func TestCheckoutBranch_FetchFails(t *testing.T) {
	env := &seqEnv{resps: []output.ExecResult{
		{ExitCode: 128, Stderr: "branch exists"},
		{ExitCode: 1, Stderr: "no remote branch"},
	}}
	err := CheckoutBranch(context.Background(), env, "acme/repo", "naoki/exec/t-1/1")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "checkout") {
		t.Errorf("error %q should mention checkout", err.Error())
	}
}

func TestStatusForReason(t *testing.T) {
	cases := []struct {
		reason ticketexecution.StoppedReason
		want   ticketexecution.Status
	}{
		{ticketexecution.StoppedReasonDone, ticketexecution.StatusSucceeded},
		{ticketexecution.StoppedReasonGaveUp, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonCancelled, ticketexecution.StatusAborted},
		{ticketexecution.StoppedReasonBudgetTokens, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonBudgetIterations, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonBudgetWallClock, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonStalled, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonProviderError, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonToolError, ticketexecution.StatusFailed},
	}
	for _, c := range cases {
		if got := StatusForReason(c.reason); got != c.want {
			t.Errorf("StatusForReason(%q) = %q, want %q", c.reason, got, c.want)
		}
	}
}

func TestSanitizeRepoKey(t *testing.T) {
	if got := SanitizeRepoKey("acme/cool-repo"); got != "acme__cool-repo" {
		t.Errorf("got %q, want acme__cool-repo", got)
	}
}
