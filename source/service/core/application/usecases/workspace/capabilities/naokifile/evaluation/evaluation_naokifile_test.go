package evaluation_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation"
	evalpayload "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload"
	naokifileagent "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run"
	evaluate "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type fakeEvaluator struct {
	queue    []evalReturn
	fallback evalReturn
}

type evalReturn struct {
	resp evaluate.Response
	err  error
}

func (f *fakeEvaluator) Execute(_ context.Context, _ evaluate.Command) (evaluate.Response, error) {
	if len(f.queue) > 0 {
		r := f.queue[0]
		f.queue = f.queue[1:]
		return r.resp, r.err
	}
	return f.fallback.resp, f.fallback.err
}

type fakeFinalizer struct {
	calls int
	note  string
	err   error
}

func (f *fakeFinalizer) Execute(_ context.Context, _ finalize.Command) (finalize.Response, error) {
	f.calls++
	if f.err != nil {
		return finalize.Response{}, f.err
	}
	return finalize.Response{Note: f.note}, nil
}

type fakeAgent struct {
	calls int
	res   naokifileagent.Response
	err   error
}

func (f *fakeAgent) Execute(_ context.Context, _ naokifileagent.Command) (naokifileagent.Response, error) {
	f.calls++
	return f.res, f.err
}

func testUseCase(eval *fakeEvaluator, fin *fakeFinalizer, agent *fakeAgent) *evaluation.UseCase {
	return evaluation.NewUseCase(eval, fin, agent, output.Discard)
}

func payloadJSON(t *testing.T, repoID string) []byte {
	t.Helper()
	b, err := json.Marshal(evalpayload.Payload{RepositoryID: repoID})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func testCommand(t *testing.T, payload []byte) evaluation.Command {
	t.Helper()
	return evaluation.Command{JobID: "job-1", Attempt: 1, Payload: payload}
}

func TestExecute_BlobOrDraftPresent_NoAgentCall(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{
		Digest: "sha256:abc", Fingerprint: "fp-1", Origin: naokifile.OriginRepoBlob,
	}}}
	fin := &fakeFinalizer{note: "digest sha256:abc"}
	agent := &fakeAgent{}
	uc := testUseCase(eval, fin, agent)

	resp, err := uc.Execute(context.Background(), testCommand(t, payloadJSON(t, "r-1")))
	if err != nil || resp.Status != job.LogStatusSucceeded {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if agent.calls != 0 || fin.calls != 1 {
		t.Fatalf("agent=%d finalize=%d", agent.calls, fin.calls)
	}
}

func TestExecute_ParseError_FallsThroughToAgent(t *testing.T) {
	parseErr := fmt.Errorf("%w: invalid yaml", evaluate.ErrParseNaokifile)
	eval := &fakeEvaluator{queue: []evalReturn{{err: parseErr}}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "digest sha256:ok", Succeeded: true}}
	uc := testUseCase(eval, &fakeFinalizer{}, agent)

	resp, err := uc.Execute(context.Background(), testCommand(t, payloadJSON(t, "r-parse")))
	if err != nil || resp.Status != job.LogStatusSucceeded || agent.calls != 1 {
		t.Fatalf("resp=%+v err=%v agent=%d", resp, err, agent.calls)
	}
}

func TestExecute_BuildImageError_FailsWithoutAgentLoop(t *testing.T) {
	buildErr := fmt.Errorf("%w: codebuild build: docker build failed", evaluate.ErrBuildImage)
	eval := &fakeEvaluator{queue: []evalReturn{{err: buildErr}}}
	agent := &fakeAgent{}
	resp, err := testUseCase(eval, &fakeFinalizer{}, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-build")))
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if resp.Status != job.LogStatusFailed {
		t.Fatalf("status=%s want FAILED", resp.Status)
	}
	if agent.calls != 0 {
		t.Fatalf("agent calls=%d want 0", agent.calls)
	}
	if !strings.Contains(resp.Note, "docker build failed") {
		t.Fatalf("note=%q", resp.Note)
	}
}

func TestExecute_BuildInfrastructureError_DoesNotEnterAgentLoop(t *testing.T) {
	buildErr := fmt.Errorf("%w: %w: registry unavailable", evaluate.ErrBuildImage, output.ErrInfrastructure)
	eval := &fakeEvaluator{queue: []evalReturn{{err: buildErr}}}
	agent := &fakeAgent{}
	_, err := testUseCase(eval, &fakeFinalizer{}, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-infra")))
	if !errors.Is(err, output.ErrInfrastructure) {
		t.Fatalf("err=%v", err)
	}
	if agent.calls != 0 {
		t.Fatalf("agent calls=%d want 0", agent.calls)
	}
}

func TestExecute_NotFound_AgentSucceeds(t *testing.T) {
	eval := &fakeEvaluator{queue: []evalReturn{{err: workspace.ErrNotFound}}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "digest sha256:ok", Succeeded: true}}
	uc := testUseCase(eval, &fakeFinalizer{}, agent)

	resp, err := uc.Execute(context.Background(), testCommand(t, payloadJSON(t, "r-2")))
	if err != nil || resp.Status != job.LogStatusSucceeded || agent.calls != 1 {
		t.Fatalf("resp=%+v err=%v agent=%d", resp, err, agent.calls)
	}
}

func TestExecute_AgentBudgetExhausted(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: workspace.ErrNotFound}}
	agent := &fakeAgent{res: naokifileagent.Response{
		Succeeded:   false,
		FailureNote: "agent gave up after 10 failed set_naokifile attempts (max 10)",
	}}
	uc := testUseCase(eval, &fakeFinalizer{}, agent)

	resp, err := uc.Execute(context.Background(), testCommand(t, payloadJSON(t, "r-4")))
	if err != nil || resp.Status != job.LogStatusFailed || !strings.Contains(resp.Note, "set_naokifile") {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestExecute_AgentNotConfigured(t *testing.T) {
	uc := evaluation.NewUseCase(&fakeEvaluator{}, &fakeFinalizer{}, nil, output.Discard)
	resp, err := uc.Execute(context.Background(), testCommand(t, payloadJSON(t, "r-x")))
	if err != nil || resp.Status != job.LogStatusFailed {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestExecute_AgentError_IsCrashClass(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: workspace.ErrNotFound}}
	agent := &fakeAgent{err: errors.New("503 LLM unavailable")}
	_, err := testUseCase(eval, &fakeFinalizer{}, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-5")))
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err=%v", err)
	}
}

func TestExecute_AgentCloneError_Unworkable(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: workspace.ErrNotFound}}
	agent := &fakeAgent{err: fmt.Errorf("%w: clone exit 128: remote: Repository not found",
		naokifileagent.ErrRepositoryInaccessible)}
	resp, err := testUseCase(eval, &fakeFinalizer{}, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-clone")))
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if resp.Status != job.LogStatusUnworkable {
		t.Fatalf("status=%s want UNWORKABLE note=%q", resp.Status, resp.Note)
	}
}

func TestExecute_AwaitingConfiguration_FastPath(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{Digest: "sha256:abc", Fingerprint: "fp-1"}}}
	fin := &fakeFinalizer{err: finalize.ErrAwaitingConfiguration}
	resp, err := testUseCase(eval, fin, &fakeAgent{}).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-1")))
	if err != nil || resp.Status != job.LogStatusFailed {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestExecute_BadPayload(t *testing.T) {
	resp, err := testUseCase(&fakeEvaluator{}, &fakeFinalizer{}, &fakeAgent{}).
		Execute(context.Background(), testCommand(t, []byte("not-json")))
	if err != nil || resp.Status != job.LogStatusFailed {
		t.Errorf("resp=%+v err=%v", resp, err)
	}
}

type recordLogger struct {
	shared *[]func(domainlog.Unknown) domainlog.Unknown
}

func newRecordLogger() *recordLogger {
	s := make([]func(domainlog.Unknown) domainlog.Unknown, 0)
	return &recordLogger{shared: &s}
}

func (r *recordLogger) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	*r.shared = append(*r.shared, mod)
	return r
}

func (r *recordLogger) Log(domainlog.Writable) {}

func hasKey(shared *[]func(domainlog.Unknown) domainlog.Unknown, key string) bool {
	u := domainlog.Unknown{}
	for _, mod := range *shared {
		u = mod(u)
	}
	for _, ns := range u.Context {
		if _, ok := ns[key]; ok {
			return true
		}
	}
	return false
}

func TestExecute_TracingFields(t *testing.T) {
	rl := newRecordLogger()
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{Digest: "sha256:abc"}}}
	uc := testUseCase(eval, &fakeFinalizer{note: "ok"}, &fakeAgent{}).WithLogger(rl)
	uc.Execute(context.Background(), testCommand(t, payloadJSON(t, "repo-trace-1"))) //nolint:errcheck
	for _, key := range []string{"job_id", "kind"} {
		if !hasKey(rl.shared, key) {
			t.Errorf("missing key %q", key)
		}
	}
}
