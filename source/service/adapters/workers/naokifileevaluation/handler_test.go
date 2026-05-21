package naokifileevaluation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/services/orchestration"
	"naokiagents/service/core/application/services/workspace"
	evaluate "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	naokifileagent "naokiagents/service/core/application/usecases/workspace/naokifileagent"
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

func (f *fakeFinalizer) Execute(_ context.Context, _ finalize_repo_eval.Command) (finalize_repo_eval.Response, error) {
	f.calls++
	if f.err != nil {
		return finalize_repo_eval.Response{}, f.err
	}
	return finalize_repo_eval.Response{Note: f.note}, nil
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

func payloadJSON(t *testing.T, repoID string) []byte {
	t.Helper()
	b, err := json.Marshal(orchestration.Payload{RepositoryID: repoID})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func newJob(payload []byte) job.Job {
	return job.Job{ID: "job-1", Kind: job.KindNaokifileEvaluation, Payload: payload, Attempt: 1}
}

func TestHandle_BlobOrDraftPresent_NoAgentCall(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{
		Digest: "sha256:abc", Fingerprint: "fp-1", Origin: naokifile.OriginRepoBlob,
	}}}
	fin := &fakeFinalizer{note: "digest sha256:abc"}
	agent := &fakeAgent{}
	h := New(eval, fin, agent, Config{})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-1")))
	if err != nil || res.Status != job.LogStatusSucceeded {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if agent.calls != 0 || fin.calls != 1 {
		t.Fatalf("agent=%d finalize=%d", agent.calls, fin.calls)
	}
}

func TestHandle_NotFound_AgentSucceeds(t *testing.T) {
	eval := &fakeEvaluator{queue: []evalReturn{{err: workspace.ErrNotFound}}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "digest sha256:ok", Succeeded: true}}
	h := New(eval, &fakeFinalizer{}, agent, Config{})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-2")))
	if err != nil || res.Status != job.LogStatusSucceeded || agent.calls != 1 {
		t.Fatalf("res=%+v err=%v agent=%d", res, err, agent.calls)
	}
}

func TestHandle_BudgetExhausted_Agent(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: workspace.ErrNotFound}}
	agent := &fakeAgent{res: naokifileagent.Response{Succeeded: false}}
	h := New(eval, &fakeFinalizer{}, agent, Config{MaxDoneFailures: 2})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-4")))
	if err != nil || res.Status != job.LogStatusFailed || !strings.Contains(res.Note, "exhausted") {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestHandle_AgentError_IsCrashClass(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: workspace.ErrNotFound}}
	agent := &fakeAgent{err: errors.New("503 LLM unavailable")}
	_, err := New(eval, &fakeFinalizer{}, agent, Config{}).Handle(context.Background(), newJob(payloadJSON(t, "r-5")))
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err=%v", err)
	}
}

func TestHandle_AwaitingConfiguration_FastPath(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{Digest: "sha256:abc", Fingerprint: "fp-1"}}}
	fin := &fakeFinalizer{err: finalize_repo_eval.ErrAwaitingConfiguration}
	res, err := New(eval, fin, &fakeAgent{}, Config{}).Handle(context.Background(), newJob(payloadJSON(t, "r-1")))
	if err != nil || res.Status != job.LogStatusFailed {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestHandle_BadPayload(t *testing.T) {
	res, err := New(&fakeEvaluator{}, &fakeFinalizer{}, &fakeAgent{}, Config{}).
		Handle(context.Background(), newJob([]byte("not-json")))
	if err != nil || res.Status != job.LogStatusFailed {
		t.Errorf("res=%+v err=%v", res, err)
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

func TestHandle_TracingFields(t *testing.T) {
	rl := newRecordLogger()
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{Digest: "sha256:abc"}}}
	h := New(eval, &fakeFinalizer{note: "ok"}, &fakeAgent{}, Config{}).WithLogger(rl)
	h.Handle(context.Background(), newJob(payloadJSON(t, "repo-trace-1"))) //nolint:errcheck
	for _, key := range []string{"job_id", "kind"} {
		if !hasKey(rl.shared, key) {
			t.Errorf("missing key %q", key)
		}
	}
}
