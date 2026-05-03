package naokifileevaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/naokifile/resolve_for_repo"
	"naokiagents/service/core/application/usecases/repos/enqueue_evaluation"
	"naokiagents/service/core/application/usecases/repos/evaluate"
	"naokiagents/service/core/application/usecases/repos/propose_naokifile"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/naokifileattempt"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// fakes

type fakeEvaluator struct {
	calls    int
	queue    []evalReturn
	fallback evalReturn
}

type evalReturn struct {
	resp evaluate.Response
	err  error
}

func (f *fakeEvaluator) Execute(_ context.Context, _ evaluate.Command) (evaluate.Response, error) {
	f.calls++
	if len(f.queue) > 0 {
		r := f.queue[0]
		f.queue = f.queue[1:]
		return r.resp, r.err
	}
	return f.fallback.resp, f.fallback.err
}

type fakeProposer struct {
	calls   int
	got     []propose_naokifile.Command
	respond func(int) (propose_naokifile.Response, error)
}

func (f *fakeProposer) Execute(_ context.Context, cmd propose_naokifile.Command) (propose_naokifile.Response, error) {
	f.got = append(f.got, cmd)
	f.calls++
	return f.respond(f.calls)
}

type fakeParser struct {
	parseFn func([]byte) (naokifile.ParseResult, error)
}

func (f *fakeParser) Parse(_ context.Context, b []byte) (naokifile.ParseResult, error) {
	if f.parseFn != nil {
		return f.parseFn(b)
	}
	// Default: synthesize a Naokifile whose fingerprint uniquely
	// reflects the input bytes, so dedup fires only when drafts
	// actually match. Tests that need a fixed fingerprint override
	// parseFn.
	n := naokifile.Naokifile{}
	n.Image.Name = string(b)
	return naokifile.ParseResult{Naokifile: n, NormalizedBytes: b}, nil
}

func (f *fakeParser) Marshal(n naokifile.Naokifile) ([]byte, error) {
	return []byte("CANONICAL"), nil
}

type fakeVirtuals struct {
	upserted []byte
}

func (f *fakeVirtuals) GetByRepoID(_ context.Context, _ string) (output.VirtualNaokifile, error) {
	return output.VirtualNaokifile{}, output.ErrNaokifileNotFound
}
func (f *fakeVirtuals) Upsert(_ context.Context, _ string, content []byte) (output.VirtualNaokifile, error) {
	f.upserted = append([]byte(nil), content...)
	return output.VirtualNaokifile{Content: content}, nil
}
func (f *fakeVirtuals) MarkSuperseded(_ context.Context, _ string) error { return nil }
func (f *fakeVirtuals) Delete(_ context.Context, _ string) error         { return nil }

type fakeBuildRepo struct {
	rows []string // "<status>:<fingerprint>"
}

var _ output.RepoImageBuildRepository = (*fakeBuildRepo)(nil)

func (f *fakeBuildRepo) Upsert(_ context.Context, b repoimagebuild.Build) (*repoimagebuild.Build, error) {
	f.rows = append(f.rows, string(b.Status)+":"+b.Fingerprint)
	out := b
	out.ID = "row-" + b.Fingerprint
	return &out, nil
}
func (f *fakeBuildRepo) MarkSucceeded(_ context.Context, _, _ string) error { return nil }
func (f *fakeBuildRepo) MarkFailed(_ context.Context, _, _ string) error    { return nil }
func (f *fakeBuildRepo) GetLatest(_ context.Context, _ string) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (f *fakeBuildRepo) GetByFingerprint(_ context.Context, _, _ string) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (f *fakeBuildRepo) UpdateSmoke(_ context.Context, _ string, _ repoimagebuild.SmokeUpdate) error {
	return nil
}

// helpers

func payloadJSON(t *testing.T, repoID string) []byte {
	t.Helper()
	b, err := json.Marshal(enqueue_evaluation.Payload{RepositoryID: repoID})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func newJob(payload []byte) job.Job {
	return job.Job{ID: "job-1", Kind: job.KindNaokifileEvaluation, Payload: payload, Attempt: 1}
}

// tests

func TestHandle_BlobOrDraftPresent_NoLLMCall(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{
		Digest:      "sha256:abc",
		Fingerprint: "fp-1",
		Origin:      naokifile.OriginRepoBlob,
	}}}
	prop := &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		t.Fatal("propose should not be called")
		return propose_naokifile.Response{}, nil
	}}
	br := &fakeBuildRepo{}
	h := New(eval, prop, &fakeParser{}, &fakeVirtuals{}, br, Config{})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-1")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusSucceeded {
		t.Errorf("status = %s, want Succeeded", res.Status)
	}
	if !strings.Contains(res.Note, "sha256:abc") {
		t.Errorf("note = %q", res.Note)
	}
	if len(br.rows) != 1 || br.rows[0] != "succeeded:fp-1" {
		t.Errorf("rows = %v, want [succeeded:fp-1]", br.rows)
	}
	if prop.calls != 0 {
		t.Errorf("propose calls = %d, want 0", prop.calls)
	}
}

func TestHandle_NotFound_ProposeSucceedsFirstTry(t *testing.T) {
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
		{resp: evaluate.Response{Digest: "sha256:def", Fingerprint: "fp-2", Origin: naokifile.OriginDatabase}},
	}}
	draft := []byte("IMAGE:\n  BASE: x\n")
	prop := &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: draft, Summary: "go"}, nil
	}}
	parser := &fakeParser{parseFn: func(b []byte) (naokifile.ParseResult, error) {
		return naokifile.ParseResult{Naokifile: naokifile.Naokifile{}, NormalizedBytes: b}, nil
	}}
	virt := &fakeVirtuals{}
	br := &fakeBuildRepo{}

	h := New(eval, prop, parser, virt, br, Config{})
	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-2")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusSucceeded {
		t.Errorf("status = %s", res.Status)
	}
	if prop.calls != 1 {
		t.Errorf("propose calls = %d, want 1", prop.calls)
	}
	if string(virt.upserted) != string(draft) {
		t.Errorf("virtual upsert = %q, want %q", virt.upserted, draft)
	}
}

func TestHandle_FirstBuildFails_SecondSucceeds(t *testing.T) {
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
		{err: errors.New("step `go build` failed")},
		{resp: evaluate.Response{Digest: "sha256:ok", Fingerprint: "fp-3", Origin: naokifile.OriginDatabase}},
	}}
	prop := &fakeProposer{respond: func(n int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: []byte(fmt.Sprintf("IMAGE: v%d\n", n))}, nil
	}}
	parser := &fakeParser{}
	br := &fakeBuildRepo{}

	h := New(eval, prop, parser, &fakeVirtuals{}, br, Config{})
	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-3")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusSucceeded {
		t.Errorf("status = %s, note=%q", res.Status, res.Note)
	}
	if prop.calls != 2 {
		t.Errorf("propose calls = %d, want 2", prop.calls)
	}
	if prop.got[1].Feedback.Kind != propose_naokifile.FeedbackBuildFailed {
		t.Errorf("second prompt feedback kind = %q, want BUILD_FAILED", prop.got[1].Feedback.Kind)
	}
	if !strings.Contains(prop.got[1].Feedback.Message, "go build") {
		t.Errorf("second prompt missing prev error: %q", prop.got[1].Feedback.Message)
	}
}

func TestHandle_BudgetExhausted_FailedRowAndCompleteFailed(t *testing.T) {
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
	}, fallback: evalReturn{err: errors.New("build failed again")}}
	prop := &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: []byte("IMAGE:\n")}, nil
	}}
	br := &fakeBuildRepo{}
	h := New(eval, prop, &fakeParser{}, &fakeVirtuals{}, br, Config{MaxProposeAttempts: 2})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-4")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusFailed {
		t.Errorf("status = %s, want Failed", res.Status)
	}
	if prop.calls != 2 {
		t.Errorf("propose calls = %d, want 2", prop.calls)
	}
	if !strings.Contains(res.Note, "exhausted") {
		t.Errorf("note = %q", res.Note)
	}
}

func TestHandle_ProposeError_IsCrashClass(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{err: resolve_for_repo.ErrNotFound}}
	prop := &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{}, errors.New("503 LLM unavailable")
	}}
	h := New(eval, prop, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, Config{})

	_, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-5")))
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err = %v, want crash-class with transport text", err)
	}
}

type fakeSmoke struct {
	calls          int
	gotRepo        string
	gotFingerprint string
	gotDigest      string
	gotImageRef    string
	err            error
	failure        *SmokeFailure
	queue          []smokeReturn
}

type smokeReturn struct {
	failure *SmokeFailure
	err     error
}

func (f *fakeSmoke) SmokeAfterBuild(_ context.Context, in SmokeAfterBuildInput) (*SmokeFailure, error) {
	f.calls++
	f.gotRepo = in.RepositoryID
	f.gotFingerprint = in.Fingerprint
	f.gotDigest = in.Digest
	f.gotImageRef = in.ImageRef
	if len(f.queue) > 0 {
		r := f.queue[0]
		f.queue = f.queue[1:]
		return r.failure, r.err
	}
	return f.failure, f.err
}

func TestHandle_SmokeRunsAfterSuccessfulBuild(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{
		Digest:      "sha256:abc",
		ImageRef:    "127.0.0.1:5000/naoki/x@sha256:abc",
		Fingerprint: "fp-1",
		Origin:      naokifile.OriginRepoBlob,
	}}}
	prop := &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		t.Fatal("propose should not be called on blob path")
		return propose_naokifile.Response{}, nil
	}}
	smoke := &fakeSmoke{}
	h := NewWithSmoke(eval, prop, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, smoke, Config{})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-1")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusSucceeded {
		t.Errorf("status = %s", res.Status)
	}
	if smoke.calls != 1 {
		t.Errorf("smoke calls = %d, want 1", smoke.calls)
	}
	if smoke.gotRepo != "r-1" || smoke.gotFingerprint != "fp-1" {
		t.Errorf("smoke args = (%q, %q)", smoke.gotRepo, smoke.gotFingerprint)
	}
	if smoke.gotDigest != "sha256:abc" || smoke.gotImageRef != "127.0.0.1:5000/naoki/x@sha256:abc" {
		t.Errorf("smoke digest/imageRef = (%q, %q)", smoke.gotDigest, smoke.gotImageRef)
	}
}

func TestHandle_SmokeCrashClassPropagates(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{
		Digest: "sha256:abc", Fingerprint: "fp-1", Origin: naokifile.OriginRepoBlob,
	}}}
	smoke := &fakeSmoke{err: output.ErrRuntimeUnavailable}
	h := NewWithSmoke(eval, &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{}, nil
	}}, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, smoke, Config{})

	_, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-1")))
	if !errors.Is(err, output.ErrRuntimeUnavailable) {
		t.Fatalf("err = %v, want crash-class ErrRuntimeUnavailable", err)
	}
}

func TestHandle_SmokeAwaitingConfiguration_FailsTerminal(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{
		Digest: "sha256:abc", Fingerprint: "fp-1", Origin: naokifile.OriginRepoBlob,
	}}}
	smoke := &fakeSmoke{err: fmt.Errorf("%w: missing_secrets=[API_KEY]", ErrAwaitingConfiguration)}
	h := NewWithSmoke(eval, &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{}, nil
	}}, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, smoke, Config{})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-1")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusFailed {
		t.Fatalf("status = %s, want Failed", res.Status)
	}
	if !strings.Contains(res.Note, "awaiting_configuration") {
		t.Fatalf("note = %q, want awaiting_configuration", res.Note)
	}
}

func TestHandle_NoSmokeWiringMeansNoSmoke(t *testing.T) {
	eval := &fakeEvaluator{fallback: evalReturn{resp: evaluate.Response{
		Digest: "sha256:abc", Fingerprint: "fp-1", Origin: naokifile.OriginRepoBlob,
	}}}
	// New() (not NewWithSmoke) leaves smoke nil — handler should still
	// succeed without invoking smoke.
	h := New(eval, &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{}, nil
	}}, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, Config{})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-1")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusSucceeded {
		t.Errorf("status = %s", res.Status)
	}
}

// fakeAttempts is a minimal in-memory NaokifileAttemptRepository for
// tests that want to inspect persisted attempt rows.
type fakeAttempts struct {
	rows []naokifileattempt.Attempt
}

func (f *fakeAttempts) Insert(_ context.Context, a naokifileattempt.Attempt) error {
	f.rows = append(f.rows, a)
	return nil
}

func TestHandle_DedupeShortCircuitsBuild(t *testing.T) {
	// Eval succeeds the *first* time only; if the handler tries to
	// build again it would return success and confuse the assertion.
	// We fail the build the first time, then expect the duplicate
	// fingerprint to short-circuit before a second build.
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
		{err: errors.New("build kaboom")},
	}, fallback: evalReturn{err: errors.New("UNEXPECTED extra eval call")}}

	// LLM returns the same draft both times — dedup should fire on
	// attempt 2.
	prop := &fakeProposer{respond: func(int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: []byte("IDENTICAL")}, nil
	}}
	attempts := &fakeAttempts{}
	h := New(eval, prop, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, Config{MaxProposeAttempts: 3}).
		WithAttempts(attempts)

	_, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-dup")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	// First eval is the not-found probe; second is the real build.
	// No third because attempt 2 dedups, and attempt 3 also dedups.
	if eval.calls != 2 {
		t.Errorf("eval calls = %d, want 2 (probe + first build, dedup skips the rest)", eval.calls)
	}
	if prop.calls != 3 {
		t.Errorf("propose calls = %d, want 3 (full budget burned on dedups)", prop.calls)
	}
	// Inspect attempt log: attempt 1 BUILD_FAILED, attempts 2 and 3 DUPLICATE.
	if len(attempts.rows) != 3 {
		t.Fatalf("attempts logged = %d, want 3", len(attempts.rows))
	}
	if got := attempts.rows[0].FeedbackKind; got != naokifileattempt.KindBuildFailed {
		t.Errorf("attempt[0].kind = %q, want BUILD_FAILED", got)
	}
	if got := attempts.rows[1].FeedbackKind; got != naokifileattempt.KindDuplicateFingerprint {
		t.Errorf("attempt[1].kind = %q, want DUPLICATE_FINGERPRINT", got)
	}
	if got := attempts.rows[2].FeedbackKind; got != naokifileattempt.KindDuplicateFingerprint {
		t.Errorf("attempt[2].kind = %q, want DUPLICATE_FINGERPRINT", got)
	}
	// Attempt 2 sees attempt 1's BUILD_FAILED feedback.
	if prop.got[1].Feedback.Kind != propose_naokifile.FeedbackBuildFailed {
		t.Errorf("attempt 2 feedback kind = %q, want BUILD_FAILED", prop.got[1].Feedback.Kind)
	}
	// Attempt 3 sees attempt 2's DUPLICATE feedback referencing the prior cause.
	if prop.got[2].Feedback.Kind != propose_naokifile.FeedbackDuplicateFingerprint {
		t.Errorf("attempt 3 feedback kind = %q, want DUPLICATE_FINGERPRINT", prop.got[2].Feedback.Kind)
	}
	if !strings.Contains(prop.got[2].Feedback.Message, "kaboom") {
		t.Errorf("dedupe feedback message = %q, want prior failure echoed", prop.got[2].Feedback.Message)
	}
}

func TestHandle_SmokeFailureFeedsBackToPropose(t *testing.T) {
	// Build always succeeds; smoke fails the first time then passes.
	// Two propose attempts; second one must see SMOKE_FAILED feedback.
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
	}, fallback: evalReturn{resp: evaluate.Response{
		Digest: "sha256:img", Fingerprint: "fp", Origin: naokifile.OriginDatabase,
	}}}
	prop := &fakeProposer{respond: func(n int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: []byte(fmt.Sprintf("DRAFT-%d", n))}, nil
	}}
	smoke := &fakeSmoke{queue: []smokeReturn{
		{failure: &SmokeFailure{Workflow: "SETUP", LogTail: "npm ERR! peer dep"}},
		{}, // success
	}}
	h := NewWithSmoke(eval, prop, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, smoke, Config{MaxProposeAttempts: 3})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-smk")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusSucceeded {
		t.Errorf("status = %s, note=%q", res.Status, res.Note)
	}
	if prop.calls != 2 {
		t.Errorf("propose calls = %d, want 2", prop.calls)
	}
	if prop.got[1].Feedback.Kind != propose_naokifile.FeedbackSmokeFailed {
		t.Errorf("attempt 2 feedback kind = %q, want SMOKE_FAILED", prop.got[1].Feedback.Kind)
	}
	if prop.got[1].Feedback.Workflow != "SETUP" {
		t.Errorf("attempt 2 feedback workflow = %q", prop.got[1].Feedback.Workflow)
	}
	if !strings.Contains(prop.got[1].Feedback.LogTail, "peer dep") {
		t.Errorf("attempt 2 feedback log tail = %q", prop.got[1].Feedback.LogTail)
	}
}

func TestHandle_SmokeAwaitingConfiguration_StopsLoopImmediately(t *testing.T) {
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
		{resp: evaluate.Response{Digest: "sha256:img", Fingerprint: "fp", Origin: naokifile.OriginDatabase}},
	}}
	prop := &fakeProposer{respond: func(n int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: []byte(fmt.Sprintf("DRAFT-%d", n))}, nil
	}}
	smoke := &fakeSmoke{err: fmt.Errorf("%w: unbound_envs=[DB_URL]", ErrAwaitingConfiguration)}
	h := NewWithSmoke(eval, prop, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, smoke, Config{MaxProposeAttempts: 3})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-smk-gate")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusFailed {
		t.Fatalf("status = %s, want Failed", res.Status)
	}
	if prop.calls != 1 {
		t.Fatalf("propose calls = %d, want 1 (no retries on config gate)", prop.calls)
	}
	if !strings.Contains(res.Note, "awaiting_configuration") {
		t.Fatalf("note = %q, want awaiting_configuration", res.Note)
	}
}

func TestHandle_MixedKindBudgetExhaustion(t *testing.T) {
	// Attempt 1: build fails. Attempt 2: build succeeds, smoke fails.
	// Attempt 3: build fails. Budget=3 exhausts terminally.
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
		{err: errors.New("build error A")},
		{resp: evaluate.Response{Digest: "sha256:x", Fingerprint: "fp2", Origin: naokifile.OriginDatabase}},
		{err: errors.New("build error C")},
	}}
	prop := &fakeProposer{respond: func(n int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: []byte(fmt.Sprintf("DRAFT-%d", n))}, nil
	}}
	smoke := &fakeSmoke{queue: []smokeReturn{
		{failure: &SmokeFailure{Workflow: "CHECK", LogTail: "tests failed"}},
	}}
	h := NewWithSmoke(eval, prop, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, smoke, Config{MaxProposeAttempts: 3})

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-mix")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusFailed {
		t.Errorf("status = %s, want Failed", res.Status)
	}
	if prop.calls != 3 {
		t.Errorf("propose calls = %d, want 3", prop.calls)
	}
	// Attempt 2 should have seen BUILD_FAILED (from attempt 1).
	if prop.got[1].Feedback.Kind != propose_naokifile.FeedbackBuildFailed {
		t.Errorf("attempt 2 feedback kind = %q, want BUILD_FAILED", prop.got[1].Feedback.Kind)
	}
	// Attempt 3 should have seen SMOKE_FAILED (from attempt 2).
	if prop.got[2].Feedback.Kind != propose_naokifile.FeedbackSmokeFailed {
		t.Errorf("attempt 3 feedback kind = %q, want SMOKE_FAILED", prop.got[2].Feedback.Kind)
	}
	if !strings.Contains(res.Note, "exhausted") {
		t.Errorf("note = %q", res.Note)
	}
}

func TestHandle_AttemptsRecordedPerIteration(t *testing.T) {
	// Two build failures then a success: expect 3 attempt rows.
	eval := &fakeEvaluator{queue: []evalReturn{
		{err: resolve_for_repo.ErrNotFound},
		{err: errors.New("build fail 1")},
		{err: errors.New("build fail 2")},
		{resp: evaluate.Response{Digest: "sha256:ok", Fingerprint: "fp-ok", Origin: naokifile.OriginDatabase}},
	}}
	prop := &fakeProposer{respond: func(n int) (propose_naokifile.Response, error) {
		return propose_naokifile.Response{Draft: []byte(fmt.Sprintf("DRAFT-%d", n))}, nil
	}}
	attempts := &fakeAttempts{}
	h := New(eval, prop, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, Config{}).
		WithAttempts(attempts)

	res, err := h.Handle(context.Background(), newJob(payloadJSON(t, "r-att")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusSucceeded {
		t.Errorf("status = %s, want Succeeded", res.Status)
	}
	if len(attempts.rows) != 3 {
		t.Fatalf("attempt rows = %d, want 3", len(attempts.rows))
	}
	if attempts.rows[0].FeedbackKind != naokifileattempt.KindBuildFailed {
		t.Errorf("row[0].kind = %q, want BUILD_FAILED", attempts.rows[0].FeedbackKind)
	}
	if attempts.rows[1].FeedbackKind != naokifileattempt.KindBuildFailed {
		t.Errorf("row[1].kind = %q, want BUILD_FAILED", attempts.rows[1].FeedbackKind)
	}
	if attempts.rows[2].FeedbackKind != "" {
		t.Errorf("row[2].kind = %q, want empty (success)", attempts.rows[2].FeedbackKind)
	}
}

func TestHandle_BadPayload(t *testing.T) {
	h := New(&fakeEvaluator{}, &fakeProposer{}, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, Config{})
	res, err := h.Handle(context.Background(), newJob([]byte("not-json")))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if res.Status != job.StatusFailed || !strings.Contains(res.Note, "payload") {
		t.Errorf("res = %+v", res)
	}
}

// recordLogger captures every With modifier across the entire derived-logger tree.
// All instances share a single *[]func so With calls on any derived logger
// are visible from the root.
type recordLogger struct {
	shared *[]func(domainlog.Unknown) domainlog.Unknown
	local  []func(domainlog.Unknown) domainlog.Unknown
}

func newRecordLogger() *recordLogger {
	s := make([]func(domainlog.Unknown) domainlog.Unknown, 0)
	return &recordLogger{shared: &s}
}

func (r *recordLogger) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	*r.shared = append(*r.shared, mod)
	next := append(append([]func(domainlog.Unknown) domainlog.Unknown{}, r.local...), mod)
	return &recordLogger{shared: r.shared, local: next}
}

func (r *recordLogger) Log(domainlog.Writable) {}

// hasKey checks whether any accumulated With modifier (across the whole tree)
// sets the given key in the "fields" or "labels" namespace.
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

// TestHandle_TracingFields asserts that Handle seeds job_id and kind on the
// correlation logger before the first use case call.
func TestHandle_TracingFields(t *testing.T) {
	rl := newRecordLogger()
	// fakeEvaluator returns a terminal success so tryEvaluate exits cleanly.
	eval := &fakeEvaluator{fallback: evalReturn{
		resp: evaluate.Response{Digest: "sha256:abc"},
	}}
	h := New(eval, &fakeProposer{}, &fakeParser{}, &fakeVirtuals{}, &fakeBuildRepo{}, Config{}).
		WithLogger(rl)

	h.Handle(context.Background(), newJob(payloadJSON(t, "repo-trace-1"))) //nolint:errcheck

	for _, key := range []string{"job_id", "kind"} {
		if !hasKey(rl.shared, key) {
			t.Errorf("logger never received key %q via With; mods count = %d", key, len(*rl.shared))
		}
	}
}
