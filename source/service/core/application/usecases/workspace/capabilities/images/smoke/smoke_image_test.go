package smoke

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	smokelib "naokiagents/service/core/application/usecases/workspace/capabilities/images/smoke/library"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

type fakeSmoker struct {
	res output.SmokeResult
	err error

	gotInput output.SmokeInput
	calls    int
}

func (f *fakeSmoker) Smoke(_ context.Context, in output.SmokeInput) (output.SmokeResult, error) {
	f.calls++
	f.gotInput = in
	return f.res, f.err
}

type fakeBuilds struct {
	update      repoimagebuild.SmokeUpdate
	updateID    string
	updateErr   error
	updateCalls int
}

func (f *fakeBuilds) Upsert(context.Context, repoimagebuild.Build) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (f *fakeBuilds) MarkSucceeded(context.Context, string, string) error { return nil }
func (f *fakeBuilds) MarkFailed(context.Context, string, string) error    { return nil }
func (f *fakeBuilds) GetLatest(context.Context, string) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (f *fakeBuilds) GetByFingerprint(context.Context, string, string) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (f *fakeBuilds) UpdateSmoke(_ context.Context, id string, s repoimagebuild.SmokeUpdate) error {
	f.updateCalls++
	f.updateID = id
	f.update = s
	return f.updateErr
}

func validNaokifile(extra map[string]naokifile.Script) naokifile.Naokifile {
	scripts := map[string]naokifile.Script{
		naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "npm install"}},
		naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "npm start"}},
	}
	for name, script := range extra {
		scripts[name] = script
	}
	return naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: naokifile.Image{
			Name: "x", Base: "alpine:3.20", Workdir: "/app",
			Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add bash"}},
		},
		Workflows: naokifile.Workflows{Scripts: scripts},
	}
}

func TestExecute_Passed(t *testing.T) {
	smk := &fakeSmoker{res: output.SmokeResult{ExitCode: 0, LogTail: "ok", Duration: 2 * time.Second}}
	bld := &fakeBuilds{}
	clock := func() time.Time { return time.Date(2026, 4, 29, 0, 0, 0, 0, time.UTC) }
	uc := NewUseCase(smk, bld, clock)

	resp, err := uc.Execute(context.Background(), Command{
		BuildID:      "b-1",
		RepositoryID: "r-1",
		Fingerprint:  "fp",
		Digest:       "sha256:abc",
		Naokifile: validNaokifile(map[string]naokifile.Script{
			"CHECK": {{Kind: naokifile.ActionRun, Run: "npm run lint"}},
		}),
		ResolvedEnv: map[string]string{"NODE_ENV": "production"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != repoimagebuild.SmokeStatusPassed {
		t.Errorf("Status = %s", resp.Status)
	}
	if smk.calls != 1 {
		t.Errorf("smoker calls = %d", smk.calls)
	}
	if bld.update.Status != repoimagebuild.SmokeStatusPassed {
		t.Errorf("persisted status = %s", bld.update.Status)
	}
	if bld.update.DurationMs != 2000 {
		t.Errorf("DurationMs = %d", bld.update.DurationMs)
	}
	if bld.updateID != "b-1" {
		t.Errorf("updateID = %s", bld.updateID)
	}
	if got := smk.gotInput.Setup; len(got) != 1 || got[0].Run != "npm install" {
		t.Errorf("setup not passed through: %+v", got)
	}
	if got := smk.gotInput.Smoke; len(got) != 1 || got[0].Run != "npm run lint" {
		t.Errorf("smoke not passed through: %+v", got)
	}
	if got := smk.gotInput.Run; len(got) != 1 || got[0].Run != "npm start" {
		t.Errorf("run not passed through: %+v", got)
	}
	if smk.gotInput.Port != 8080 {
		t.Errorf("Port = %d want 8080", smk.gotInput.Port)
	}
}

func TestExecute_FailedIsRecordedAndReturnsTypedError(t *testing.T) {
	smk := &fakeSmoker{res: output.SmokeResult{
		ExitCode: 1, Failed: "SETUP", FailedStep: 2, FailedCommand: "bundle exec rails db:prepare",
		LogTail: "boom", Duration: 500 * time.Millisecond,
	}}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	resp, err := uc.Execute(context.Background(), Command{
		BuildID:   "b-1",
		Digest:    "sha256:abc",
		Naokifile: validNaokifile(nil),
	})
	if !errors.Is(err, ErrSmokeFailed) {
		t.Fatalf("expected ErrSmokeFailed, got %v", err)
	}
	if resp.Status != repoimagebuild.SmokeStatusFailed {
		t.Errorf("Status = %s", resp.Status)
	}
	if bld.update.Status != repoimagebuild.SmokeStatusFailed || bld.update.FailedIn != "SETUP" {
		t.Errorf("persisted = %+v", bld.update)
	}
	if !strings.Contains(err.Error(), `SETUP: step 2 "bundle exec rails db:prepare" exited 1`) {
		t.Fatalf("error lacks actionable failure: %v", err)
	}
	if resp.FailedStep != 2 || resp.FailedCommand == "" {
		t.Fatalf("response lost failure detail: %+v", resp)
	}
}

func TestExecute_RuntimeUnavailableIsCrashClass(t *testing.T) {
	smk := &fakeSmoker{err: output.ErrRuntimeUnavailable}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	_, err := uc.Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc",
		Naokifile: validNaokifile(nil),
	})
	if !errors.Is(err, output.ErrRuntimeUnavailable) {
		t.Fatalf("expected runtime unavailable, got %v", err)
	}
	if bld.updateCalls != 0 {
		t.Errorf("verdict should not be persisted on crash-class, got %d updates", bld.updateCalls)
	}
}

func TestExecute_NoSetupNoSmokeEntryIsSkipped(t *testing.T) {
	smk := &fakeSmoker{}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	// Build a NAOKIFILE with no SETUP, CHECK, or RUN.
	n := validNaokifile(nil)
	delete(n.Workflows.Scripts, naokifile.SetupScriptName)
	delete(n.Workflows.Scripts, naokifile.RunScriptName)

	resp, err := uc.Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc",
		Naokifile: n,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != repoimagebuild.SmokeStatusSkipped {
		t.Errorf("Status = %s (want skipped)", resp.Status)
	}
	if smk.calls != 0 {
		t.Errorf("smoker should not be invoked when nothing to run, calls = %d", smk.calls)
	}
	if bld.update.Status != repoimagebuild.SmokeStatusSkipped {
		t.Errorf("persisted = %+v", bld.update)
	}
	if bld.update.SkipReason != repoimagebuild.SkipReasonNoWorkflowScripts {
		t.Errorf("SkipReason = %q (want %q)", bld.update.SkipReason, repoimagebuild.SkipReasonNoWorkflowScripts)
	}
}

func TestExecute_FallbackTimeoutWhenRuntimeTimeoutEmpty(t *testing.T) {
	smk := &fakeSmoker{res: output.SmokeResult{ExitCode: 0}}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	_, err := uc.Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc",
		Naokifile: validNaokifile(nil),
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if smk.gotInput.Timeout != 30*time.Minute {
		t.Errorf("Timeout = %s (want 30m NAOKIFILE default)", smk.gotInput.Timeout)
	}
}

func TestExecute_RuntimeTimeoutClampedToMax(t *testing.T) {
	smk := &fakeSmoker{res: output.SmokeResult{ExitCode: 0}}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	n := validNaokifile(nil)
	n.Workflows.Environment.Timeout = "1h" // exceeds MaxTimeout
	_, _ = uc.Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc", Naokifile: n,
	})
	if smk.gotInput.Timeout != MaxTimeout {
		t.Errorf("Timeout = %s (want %s clamp)", smk.gotInput.Timeout, MaxTimeout)
	}
}

func TestExecute_RuntimeTimeoutHonoredWhenWithinBounds(t *testing.T) {
	smk := &fakeSmoker{res: output.SmokeResult{ExitCode: 0}}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	n := validNaokifile(nil)
	n.Workflows.Environment.Timeout = "3m"
	_, _ = uc.Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc", Naokifile: n,
	})
	if smk.gotInput.Timeout != 3*time.Minute {
		t.Errorf("Timeout = %s (want 3m)", smk.gotInput.Timeout)
	}
}

func TestExecute_DigestRequired(t *testing.T) {
	uc := NewUseCase(&fakeSmoker{}, &fakeBuilds{}, nil)
	_, err := uc.Execute(context.Background(), Command{BuildID: "b-1", Naokifile: validNaokifile(nil)})
	if err == nil {
		t.Fatalf("expected error for empty digest")
	}
}

func TestExecute_BuildIDRequired(t *testing.T) {
	uc := NewUseCase(&fakeSmoker{}, &fakeBuilds{}, nil)
	_, err := uc.Execute(context.Background(), Command{Digest: "sha256:abc", Naokifile: validNaokifile(nil)})
	if err == nil {
		t.Fatalf("expected error for empty build_id")
	}
}

// The smoker injects secrets as environment variables, so a project that dumps
// its own environment writes them into LogTail — and LogTail is persisted.
func TestExecute_SecretsAreMaskedBeforeTheyArePersisted(t *testing.T) {
	const secret = "sk-live-9f3a2b7c"
	smk := &fakeSmoker{res: output.SmokeResult{
		ExitCode: 0,
		LogTail:  "+ export DEEPSEEK_API_KEY=" + secret + "\nlistening on 3000\n",
	}}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	resp, err := uc.Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc",
		Naokifile:       validNaokifile(nil),
		ResolvedEnv:     map[string]string{"PORT": "3000"},
		ResolvedSecrets: map[string]string{"DEEPSEEK_API_KEY": secret},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for name, got := range map[string]string{"persisted": bld.update.LogTail, "response": resp.LogTail} {
		if strings.Contains(got, secret) {
			t.Errorf("%s log still carries the secret: %q", name, got)
		}
		if !strings.Contains(got, smokelib.RedactionMask) {
			t.Errorf("%s log was not masked: %q", name, got)
		}
		// The plaintext half of the resolve is what makes the log readable.
		if !strings.Contains(got, "listening on 3000") {
			t.Errorf("%s log lost non-sensitive output: %q", name, got)
		}
	}
}

// A failing smoke is the log someone will actually open, so it is the one that
// must not hand them a secret.
func TestExecute_SecretsAreMaskedOnFailureToo(t *testing.T) {
	const secret = "postgres://user:hunter2@db:5432/app"
	smk := &fakeSmoker{res: output.SmokeResult{
		ExitCode: 1, Failed: "CHECK",
		LogTail: "connect " + secret + ": refused\n",
	}}
	bld := &fakeBuilds{}
	uc := NewUseCase(smk, bld, nil)

	resp, _ := uc.Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc",
		Naokifile: validNaokifile(map[string]naokifile.Script{
			"CHECK": {{Kind: naokifile.ActionRun, Run: "npm run lint"}},
		}),
		ResolvedSecrets: map[string]string{"DATABASE_URL": secret},
	})
	if strings.Contains(bld.update.LogTail, "hunter2") || strings.Contains(resp.LogTail, "hunter2") {
		t.Fatalf("secret survived a failed smoke: persisted=%q response=%q", bld.update.LogTail, resp.LogTail)
	}
}

func TestExecute_FailedRunWithExitZeroIsNotAPass(t *testing.T) {
	smk := &fakeSmoker{res: output.SmokeResult{ExitCode: 0, Failed: "RUN", Message: "RUN exited with code 0 before listening on port 8080"}}
	bld := &fakeBuilds{}
	resp, err := NewUseCase(smk, bld, nil).Execute(context.Background(), Command{
		BuildID: "b-1", Digest: "sha256:abc", Naokifile: validNaokifile(nil),
	})
	if !errors.Is(err, ErrSmokeFailed) || resp.Status != repoimagebuild.SmokeStatusFailed {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}
