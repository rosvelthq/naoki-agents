package library

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/naokifile/completiongate"
	"naokiagents/service/core/application/library/tracing"
	"naokiagents/service/core/application/unit"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// gateEnv answers the two git queries the gate makes. Embedding the port keeps
// every other method absent, so an unexpected call panics instead of passing.
type gateEnv struct {
	unit.Executor
	diff      string
	untracked string
	err       error
}

func (e *gateEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	if e.err != nil {
		return unit.Result{}, e.err
	}
	for _, arg := range command {
		if arg == "ls-files" {
			return unit.Result{Stdout: e.untracked}, nil
		}
	}
	return unit.Result{Stdout: e.diff}, nil
}

func gateSession(env unit.Executor) []*Session {
	return []*Session{{
		Env:     interfaces.ExecWorkspace{ShortName: "api"},
		Pod:     env,
		BaseSHA: "basesha",
	}}
}

// gateCaptureLogger records entries after applying With modifiers, the same way
// real adapters do — needed to assert job_id enrichment from the request ctx.
type gateCaptureLogger struct {
	mods    []func(domainlog.Unknown) domainlog.Unknown
	entries *[]domainlog.Writable
}

func (g *gateCaptureLogger) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	child := &gateCaptureLogger{entries: g.entries}
	child.mods = append(append([]func(domainlog.Unknown) domainlog.Unknown{}, g.mods...), mod)
	return child
}

func (g *gateCaptureLogger) Log(w domainlog.Writable) {
	if g.entries == nil {
		return
	}
	*g.entries = append(*g.entries, domainlog.Apply(w, g.mods))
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

func TestCompletionGateLogsWhenBlocking(t *testing.T) {
	t.Parallel()
	var entries []domainlog.Writable
	log := &gateCaptureLogger{entries: &entries}
	ctx := tracing.WithFields(context.Background(), "job_id", "job-1")

	gate := NaokifileCompletionGate(gateSession(&gateEnv{diff: ".naoki/NAOKIFILE\n"}), completiongate.NewLedger(), log)
	if ok, _ := gate(ctx); ok {
		t.Fatal("expected block")
	}
	if len(entries) != 1 {
		t.Fatalf("want one warn, got %d", len(entries))
	}
	w, ok := entries[0].(domainlog.Warn)
	if !ok {
		t.Fatalf("want Warn, got %T", entries[0])
	}
	if w.Message != "naokifile completion gate blocked done" {
		t.Fatalf("message = %q", w.Message)
	}
	fields := w.Context["fields"]
	if fields["workspace"] != "api" {
		t.Fatalf("workspace = %v", fields["workspace"])
	}
	if fields["reason"] == nil || fields["reason"] == "" {
		t.Fatalf("reason missing: %v", fields)
	}
	if fields["job_id"] != "job-1" {
		t.Fatalf("job_id not enriched from ctx: %v", fields)
	}
}

func TestCompletionGateSilentWhenAllowing(t *testing.T) {
	t.Parallel()
	var entries []domainlog.Writable
	log := &gateCaptureLogger{entries: &entries}
	ledger := completiongate.NewLedger()
	ledger.RecordValidated("api", "hash-1", false)
	ledger.RecordBuild("api", "hash-1", true)

	gate := NaokifileCompletionGate(gateSession(&gateEnv{diff: ".naoki/NAOKIFILE\n"}), ledger, log)
	if ok, reason := gate(tracing.WithFields(context.Background(), "job_id", "job-1")); !ok {
		t.Fatalf("expected allow: %s", reason)
	}
	if len(entries) != 0 {
		t.Fatalf("passing gate must not log, got %#v", entries)
	}
}

func TestCompletionGateLogsGitError(t *testing.T) {
	t.Parallel()
	var entries []domainlog.Writable
	log := &gateCaptureLogger{entries: &entries}
	ctx := tracing.WithFields(context.Background(), "job_id", "job-1")

	gate := NaokifileCompletionGate(gateSession(&gateEnv{err: errors.New("exec refused")}), completiongate.NewLedger(), log)
	if ok, _ := gate(ctx); !ok {
		t.Fatal("git failure must fail open")
	}
	if len(entries) != 1 {
		t.Fatalf("want one warn, got %d", len(entries))
	}
	w, ok := entries[0].(domainlog.Warn)
	if !ok {
		t.Fatalf("want Warn, got %T", entries[0])
	}
	if w.Message != "naokifile completion gate could not read workspace diff" {
		t.Fatalf("message = %q", w.Message)
	}
	if w.Context["fields"]["job_id"] != "job-1" {
		t.Fatalf("job_id not enriched from ctx: %v", w.Context["fields"])
	}
}
