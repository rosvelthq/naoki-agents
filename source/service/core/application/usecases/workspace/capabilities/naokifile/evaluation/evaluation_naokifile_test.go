package evaluation_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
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
	last  naokifileagent.Command
	res   naokifileagent.Response
	err   error
}

func (f *fakeAgent) Execute(_ context.Context, cmd naokifileagent.Command) (naokifileagent.Response, error) {
	f.calls++
	f.last = cmd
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
	return evaluation.Command{JobID: "job-1", OrganizationID: "org-1", Attempt: 1, Payload: payload}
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

func TestExecute_AgentRunsForTheOrganizationOfTheJob(t *testing.T) {
	parseErr := fmt.Errorf("%w: invalid yaml", evaluate.ErrParseNaokifile)
	eval := &fakeEvaluator{queue: []evalReturn{{err: parseErr}}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "digest sha256:ok", Succeeded: true}}

	if _, err := testUseCase(eval, &fakeFinalizer{}, agent).Execute(context.Background(), testCommand(t, payloadJSON(t, "r-org"))); err != nil {
		t.Fatal(err)
	}
	if agent.last.OrganizationID != "org-1" || agent.last.JobID != "job-1" || agent.last.RepoID != "r-org" {
		t.Fatalf("agent command = %+v", agent.last)
	}
}

func TestExecute_BuildImageError_AgentRepairsFromFailure(t *testing.T) {
	buildErr := fmt.Errorf("%w: codebuild build: docker build failed", evaluate.ErrBuildImage)
	eval := &fakeEvaluator{queue: []evalReturn{{err: buildErr}}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "digest sha256:ok", Succeeded: true}}
	resp, err := testUseCase(eval, &fakeFinalizer{}, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-build")))
	if err != nil || resp.Status != job.LogStatusSucceeded {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if agent.calls != 1 || !strings.Contains(agent.last.PriorFailure, "docker build failed") {
		t.Fatalf("agent calls=%d prior=%q", agent.calls, agent.last.PriorFailure)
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
	eval := &fakeEvaluator{queue: []evalReturn{{err: interfaces.ErrNaokifileNotFound}}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "digest sha256:ok", Succeeded: true}}
	uc := testUseCase(eval, &fakeFinalizer{}, agent)

	resp, err := uc.Execute(context.Background(), testCommand(t, payloadJSON(t, "r-2")))
	if err != nil || resp.Status != job.LogStatusSucceeded || agent.calls != 1 {
		t.Fatalf("resp=%+v err=%v agent=%d", resp, err, agent.calls)
	}
}

func TestExecute_AgentBudgetExhausted(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: interfaces.ErrNaokifileNotFound}}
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
	eval := &fakeEvaluator{fallback: evalReturn{err: interfaces.ErrNaokifileNotFound}}
	agent := &fakeAgent{err: errors.New("503 LLM unavailable")}
	_, err := testUseCase(eval, &fakeFinalizer{}, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-5")))
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err=%v", err)
	}
}

func TestExecute_AgentCloneError_Unworkable(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: interfaces.ErrNaokifileNotFound}}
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

func TestExecute_SmokeFailureFastPath_AgentGetsActionableReason(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{Digest: "sha256:abc", Fingerprint: "fp-1"}}}
	fin := &fakeFinalizer{err: &finalize.ErrSmokeToolFailure{
		Workflow: "RUN", Message: "the app listens on 127.0.0.1:3000 only; bind it to 0.0.0.0",
	}}
	agent := &fakeAgent{res: naokifileagent.Response{FailureNote: "agent gave up"}}
	resp, err := testUseCase(eval, fin, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-1")))
	if err != nil || resp.Status != job.LogStatusFailed {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	prior := agent.last.PriorFailure
	if agent.calls != 1 || !strings.Contains(prior, "smoke failed in RUN") || !strings.Contains(prior, "127.0.0.1:3000") {
		t.Fatalf("agent calls=%d prior=%q", agent.calls, prior)
	}
}

func TestExecute_MissingNaokifile_NoPriorFailure(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: interfaces.ErrNaokifileNotFound}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "ok", Succeeded: true}}
	if _, err := testUseCase(eval, &fakeFinalizer{}, agent).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-new"))); err != nil {
		t.Fatalf("err=%v", err)
	}
	if agent.last.PriorFailure != "" {
		t.Fatalf("prior=%q want empty", agent.last.PriorFailure)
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

type fakeProfiler struct {
	calls []naokifileagent.ProfileCommand
	panic bool
}

func (f *fakeProfiler) StartProfile(_ context.Context, cmd naokifileagent.ProfileCommand) {
	f.calls = append(f.calls, cmd)
	if f.panic {
		panic("profiler exploded")
	}
}

func TestExecute_ProfileStartsAfterAFastPathSuccess(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{Digest: "sha256:abc"}}}
	prof := &fakeProfiler{}
	resp, err := testUseCase(eval, &fakeFinalizer{note: "ok"}, &fakeAgent{}).WithProfiler(prof).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-fast")))
	if err != nil || resp.Status != job.LogStatusSucceeded {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if len(prof.calls) != 1 {
		t.Fatalf("profile calls = %d", len(prof.calls))
	}
	c := prof.calls[0]
	if c.JobID != "job-1" || c.OrganizationID != "org-1" || c.RepoID != "r-fast" || c.Trigger != "fast_path" || c.Log == nil {
		t.Fatalf("profile command = %+v", c)
	}
}

func TestExecute_ProfileStartsAfterAnAgentSuccessOnly(t *testing.T) {
	prof := &fakeProfiler{}
	eval := &fakeEvaluator{fallback: evalReturn{err: interfaces.ErrNaokifileNotFound}}
	agent := &fakeAgent{res: naokifileagent.Response{Note: "ok", Succeeded: true}}
	if _, err := testUseCase(eval, &fakeFinalizer{}, agent).WithProfiler(prof).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-agent"))); err != nil {
		t.Fatal(err)
	}
	if len(prof.calls) != 1 || prof.calls[0].Trigger != "agent" || prof.calls[0].RepoID != "r-agent" {
		t.Fatalf("calls = %+v", prof.calls)
	}

	// No profile for a failed, unworkable or crashed evaluation.
	for name, agent := range map[string]*fakeAgent{
		"budget":     {res: naokifileagent.Response{FailureNote: "gave up"}},
		"unworkable": {err: fmt.Errorf("%w: gone", naokifileagent.ErrRepositoryInaccessible)},
		"crash":      {err: errors.New("503")},
	} {
		prof := &fakeProfiler{}
		_, _ = testUseCase(&fakeEvaluator{fallback: evalReturn{err: interfaces.ErrNaokifileNotFound}}, &fakeFinalizer{}, agent).
			WithProfiler(prof).Execute(context.Background(), testCommand(t, payloadJSON(t, "r-x")))
		if len(prof.calls) != 0 {
			t.Fatalf("%s: profile started after a failure", name)
		}
	}
}

func TestExecute_ProfilerCannotFailTheEvaluation(t *testing.T) {
	prof := &fakeProfiler{panic: true}
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{Digest: "sha256:abc"}}}
	resp, err := testUseCase(eval, &fakeFinalizer{note: "ok"}, &fakeAgent{}).WithProfiler(prof).
		Execute(context.Background(), testCommand(t, payloadJSON(t, "r-1")))
	if err != nil || resp.Status != job.LogStatusSucceeded || resp.Note != "ok" || len(prof.calls) != 1 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}

	agent := &fakeAgent{res: naokifileagent.Response{Note: "agent ok", Succeeded: true}}
	resp, err = testUseCase(&fakeEvaluator{fallback: evalReturn{err: interfaces.ErrNaokifileNotFound}}, &fakeFinalizer{}, agent).
		WithProfiler(prof).Execute(context.Background(), testCommand(t, payloadJSON(t, "r-2")))
	if err != nil || resp.Status != job.LogStatusSucceeded || resp.Note != "agent ok" {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}
