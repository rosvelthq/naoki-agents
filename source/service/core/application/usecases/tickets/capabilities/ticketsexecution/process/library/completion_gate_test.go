package library

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/naokifile/completiongate"
	"naokiagents/service/core/ports/output"
)

// gateEnv answers the two git queries the gate makes. Embedding the port keeps
// every other method absent, so an unexpected call panics instead of passing.
type gateEnv struct {
	output.Environment
	diff      string
	untracked string
	err       error
}

func (e *gateEnv) Exec(_ context.Context, command []string, _ string) (output.ExecResult, error) {
	if e.err != nil {
		return output.ExecResult{}, e.err
	}
	for _, arg := range command {
		if arg == "ls-files" {
			return output.ExecResult{Stdout: e.untracked}, nil
		}
	}
	return output.ExecResult{Stdout: e.diff}, nil
}

func gateSession(env output.Environment) []*Session {
	return []*Session{{
		Env:         WorkspaceEnv{ShortName: "api"},
		Environment: env,
		BaseSHA:     "basesha",
	}}
}

func TestCompletionGateAllowsWhenNaokifileUntouched(t *testing.T) {
	t.Parallel()
	gate := NaokifileCompletionGate(gateSession(&gateEnv{diff: "src/main.go\n"}), completiongate.NewLedger(), nil)
	if ok, reason := gate(context.Background()); !ok {
		t.Fatalf("unrelated changes must not be gated: %s", reason)
	}
}

func TestCompletionGateBlocksUnverifiedChange(t *testing.T) {
	t.Parallel()
	gate := NaokifileCompletionGate(gateSession(&gateEnv{diff: ".naoki/NAOKIFILE\n"}), completiongate.NewLedger(), nil)
	ok, reason := gate(context.Background())
	if ok {
		t.Fatal("an unverified NAOKIFILE change must block done")
	}
	if !strings.Contains(reason, "api") || !strings.Contains(reason, ".naoki/NAOKIFILE") {
		t.Fatalf("reason must name the workspace and the file, got %q", reason)
	}
}

// A brand new file is not in the diff against base; it only shows as untracked.
func TestCompletionGateSeesUntrackedNaokifile(t *testing.T) {
	t.Parallel()
	gate := NaokifileCompletionGate(gateSession(&gateEnv{untracked: ".naoki/NAOKIFILE\n"}), completiongate.NewLedger(), nil)
	if ok, _ := gate(context.Background()); ok {
		t.Fatal("a newly added NAOKIFILE must block done too")
	}
}

func TestCompletionGateAllowsVerifiedChange(t *testing.T) {
	t.Parallel()
	ledger := completiongate.NewLedger()
	ledger.RecordValidated("api", "hash-1", false)
	ledger.RecordBuild("api", "hash-1", true)

	gate := NaokifileCompletionGate(gateSession(&gateEnv{diff: ".naoki/NAOKIFILE\n"}), ledger, nil)
	if ok, reason := gate(context.Background()); !ok {
		t.Fatalf("a validated and built change must pass: %s", reason)
	}
}

// The gate has no evidence of a problem when it cannot read git, and blocking
// would strand the agent with no tool to unblock itself.
func TestCompletionGateFailsOpenOnGitError(t *testing.T) {
	t.Parallel()
	gate := NaokifileCompletionGate(gateSession(&gateEnv{err: errors.New("exec refused")}), completiongate.NewLedger(), nil)
	if ok, reason := gate(context.Background()); !ok {
		t.Fatalf("git failure must not block completion: %s", reason)
	}
}
