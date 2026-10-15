package run

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

// ---- fakes for one sandbox ---------------------------------------------------

type fakeEcosystems struct {
	mu        sync.Mutex
	spec      ecosystem.Spec
	provision int
	destroyed []ecosystem.EcosystemRef
	head      string
	listing   string
}

func (f *fakeEcosystems) Declaration() ecosystem.Declaration {
	return ecosystem.Declaration{Capabilities: []ecosystem.Capability{ecosystem.CapLabels}}
}
func (f *fakeEcosystems) Provision(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.spec = spec
	f.provision++
	return ecosystem.Provisioned{Ref: "eco-1", Units: []ecosystem.ProvisionedUnit{{Name: DefaultWorkspace, Ref: "unit-1"}}}, nil
}
func (f *fakeEcosystems) Destroy(_ context.Context, ref ecosystem.EcosystemRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.destroyed = append(f.destroyed, ref)
	return nil
}
func (f *fakeEcosystems) Exec(_ context.Context, _ ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	joined := strings.Join(cmd.Argv, " ")
	switch {
	case strings.Contains(joined, "rev-parse HEAD"):
		return ecosystem.ExecResult{Stdout: f.head + "\n"}, nil
	case strings.Contains(joined, "find . -maxdepth 3"):
		return ecosystem.ExecResult{Stdout: f.listing}, nil
	}
	return ecosystem.ExecResult{}, nil
}

type fakeRepos struct{ output.VCSRepositoryRepository }

func (fakeRepos) GetByID(context.Context, string) (*vcs.Repository, error) {
	return &vcs.Repository{ID: "repo-1", FullName: "acme/web", InstallationRID: "inst", DefaultBranch: "main"}, nil
}

type fakeProvider struct{ output.VCSProvider }

func (fakeProvider) InstallationCloneURL(context.Context, string, string) (string, error) {
	return "https://example.invalid/acme/web.git", nil
}

type fakeRegistry struct{}

func (fakeRegistry) ForInstallation(context.Context, string) (output.VCSProvider, error) {
	return fakeProvider{}, nil
}

// scriptedLoop calls set_repo_profile with args, then stops the way it is told.
type scriptedLoop struct {
	in     agentloopsvc.RunInput
	args   map[string]string
	result agentloopsvc.RunResult
	err    error
	panics bool
}

func (l *scriptedLoop) Run(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	l.in = in
	if l.panics {
		panic("loop exploded")
	}
	if l.args != nil {
		raw, _ := json.Marshal(l.args)
		for _, tool := range in.Tools {
			if tool.Schema().Name == "set_repo_profile" {
				if _, err := tool.Execute(ctx, output.LLMToolCall{Arguments: raw}); err != nil {
					return agentloopsvc.RunResult{}, err
				}
			}
		}
	}
	return l.result, l.err
}

type syncLogger struct {
	mu      sync.Mutex
	entries []domainlog.Writable
	logged  chan struct{}
}

func newSyncLogger() *syncLogger { return &syncLogger{logged: make(chan struct{}, 16)} }

func (l *syncLogger) Log(e domainlog.Writable) {
	l.mu.Lock()
	l.entries = append(l.entries, e)
	l.mu.Unlock()
	l.logged <- struct{}{}
}
func (l *syncLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return l }

func (l *syncLogger) waitFor(t *testing.T, msg string) domainlog.Unknown {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		l.mu.Lock()
		for _, e := range l.entries {
			var u domainlog.Unknown
			switch v := e.(type) {
			case domainlog.Info:
				u = v.Unknown
			case domainlog.Warn:
				u = v.Unknown
			case domainlog.Error:
				u = v.Unknown
			}
			if strings.Contains(u.Message, msg) {
				l.mu.Unlock()
				return u
			}
		}
		l.mu.Unlock()
		select {
		case <-l.logged:
		case <-deadline:
			t.Fatalf("no log %q", msg)
		}
	}
}

func profileUseCase(eco *fakeEcosystems, loop agentloopsvc.AgentLoop, mem *fakeMemory) *UseCase {
	u := NewUseCase(eco, fakeRepos{}, fakeRegistry{}, nil, loop, nil, nil, nil, nil, nil, Config{})
	if mem != nil {
		u.WithMemory(mem)
	}
	return u
}

func profileCmd() ProfileCommand {
	return ProfileCommand{JobID: "job-1", OrganizationID: "org-1", RepoID: "repo-1", Trigger: "fast_path"}
}

// ---- tests ---------------------------------------------------------------------

func TestProfileOffWithoutMemoryOrOrganization(t *testing.T) {
	eco := &fakeEcosystems{}
	res, err := profileUseCase(eco, &scriptedLoop{}, nil).Profile(context.Background(), profileCmd())
	if err != nil || res.Skipped != ProfileSkippedOff || eco.provision != 0 {
		t.Fatalf("res=%+v err=%v provision=%d", res, err, eco.provision)
	}
	cmd := profileCmd()
	cmd.OrganizationID = ""
	res, _ = profileUseCase(eco, &scriptedLoop{}, &fakeMemory{}).Profile(context.Background(), cmd)
	if res.Skipped != ProfileSkippedOff || eco.provision != 0 {
		t.Fatalf("no org: res=%+v", res)
	}
}

func TestProfileCurrentCostsNoSandbox(t *testing.T) {
	eco := &fakeEcosystems{}
	mem := &fakeMemory{wantProfile: func(string) (bool, error) { return false, nil }}
	loop := &scriptedLoop{}
	res, err := profileUseCase(eco, loop, mem).Profile(context.Background(), profileCmd())
	if err != nil || res.Skipped != ProfileSkippedCurrent {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if eco.provision != 0 || loop.in.Tools != nil || !slices.Equal(mem.wantHeads, []string{""}) {
		t.Fatalf("provision=%d heads=%v", eco.provision, mem.wantHeads)
	}
}

func TestProfileAtTheSameHeadStopsAfterTheClone(t *testing.T) {
	eco := &fakeEcosystems{head: "abc"}
	mem := &fakeMemory{wantProfile: func(head string) (bool, error) { return head == "", nil }}
	loop := &scriptedLoop{}
	res, err := profileUseCase(eco, loop, mem).Profile(context.Background(), profileCmd())
	if err != nil || res.Skipped != ProfileSkippedHead {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !slices.Equal(mem.wantHeads, []string{"", "abc"}) || loop.in.Tools != nil || len(eco.destroyed) != 1 {
		t.Fatalf("heads=%v destroyed=%v", mem.wantHeads, eco.destroyed)
	}
}

func TestProfileRunsAShortReadOnlyLoopAndSavesTheSections(t *testing.T) {
	eco := &fakeEcosystems{head: "abc", listing: "./package.json\n./pnpm-lock.yaml\n"}
	mem := &fakeMemory{
		wantProfile: func(string) (bool, error) { return true, nil },
		profileRes: interfaces.NaokifileRepositoryProfileResult{
			Map: interfaces.NaokifileLessonResult{Written: true},
			Sections: []interfaces.NaokifileProfileSectionResult{
				{Title: "Conventions", Result: interfaces.NaokifileLessonResult{Written: true}},
				{Title: "Run, test, verify", Result: interfaces.NaokifileLessonResult{Reason: "duplicate"}},
			},
		},
	}
	loop := &scriptedLoop{
		args:   map[string]string{"overview": "a web app", "run_test_verify": "go test ./...", "conventions": "src/ by feature"},
		result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone, IterationCount: 7},
	}
	res, err := profileUseCase(eco, loop, mem).Profile(context.Background(), profileCmd())
	if err != nil || res.Skipped != "" || res.Written != 2 || res.Iterations != 7 || res.StopReason != string(agentloopsvc.StopDone) {
		t.Fatalf("res=%+v err=%v", res, err)
	}

	var names []string
	for _, tool := range loop.in.Tools {
		names = append(names, tool.Schema().Name)
	}
	if !slices.Equal(names, []string{"list_dir", "find_files", "grep", "read_file", "set_repo_profile"}) {
		t.Fatalf("tools = %v", names)
	}
	if o := loop.in.Options; o.MaxIterations != ProfileMaxIterations || o.MaxWallClock != ProfileWallClock {
		t.Fatalf("options = %+v", o)
	}
	if !strings.Contains(loop.in.Conversation[0].Content, "acme/web") {
		t.Fatalf("prompt = %s", loop.in.Conversation[0].Content)
	}
	// Its own sandbox, reaped by phase and age, never by the finished job.
	if eco.spec.Name != "job-1-profile" || eco.spec.Labels["naoki.phase"] != ProfilePhase || eco.spec.Labels["naoki.job_id"] != "" {
		t.Fatalf("spec = %+v", eco.spec)
	}
	if len(eco.destroyed) != 1 {
		t.Fatalf("destroyed = %v", eco.destroyed)
	}

	req := mem.profileReq
	if req == nil || req.Scope.OrganizationID != "org-1" || req.Scope.RepositoryID != "repo-1" || req.JobID != "job-1" ||
		req.Anchor != "abc" || req.Overview != "a web app" || !slices.Contains(req.Tags, "pnpm") {
		t.Fatalf("req = %+v", req)
	}
	// Catalogue order, only what was saved.
	if len(req.Sections) != 2 || req.Sections[0].Title != "Conventions" || req.Sections[1].Title != "Run, test, verify" {
		t.Fatalf("sections = %+v", req.Sections)
	}
}

func TestProfileKeepsWhatWasSavedWhenTheLoopFails(t *testing.T) {
	eco := &fakeEcosystems{head: "abc"}
	mem := &fakeMemory{wantProfile: func(string) (bool, error) { return true, nil }, profileErr: errors.New("db down")}
	loop := &scriptedLoop{args: map[string]string{"run_test_verify": "go test ./..."}, err: errors.New("provider 503"),
		result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopProviderError, IterationCount: 3}}
	res, err := profileUseCase(eco, loop, mem).Profile(context.Background(), profileCmd())
	if err == nil || !strings.Contains(err.Error(), "provider 503") || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("err = %v", err)
	}
	if mem.profileReq == nil || len(mem.profileReq.Sections) != 1 || res.Iterations != 3 || len(eco.destroyed) != 1 {
		t.Fatalf("res=%+v req=%+v destroyed=%v", res, mem.profileReq, eco.destroyed)
	}

	// Nothing buffered: nothing to save.
	mem2 := &fakeMemory{wantProfile: func(string) (bool, error) { return true, nil }}
	if _, err := profileUseCase(&fakeEcosystems{}, &scriptedLoop{}, mem2).Profile(context.Background(), profileCmd()); err != nil || mem2.profileReq != nil {
		t.Fatalf("err=%v req=%+v", err, mem2.profileReq)
	}
}

func TestStartProfileReturnsAtOnceAndOnlyLogs(t *testing.T) {
	// A panicking loop is recovered and logged; the caller already returned.
	eco := &fakeEcosystems{head: "abc"}
	mem := &fakeMemory{wantProfile: func(string) (bool, error) { return true, nil }}
	log := newSyncLogger()
	cmd := profileCmd()
	cmd.Log = log
	ctx, cancel := context.WithCancel(context.Background())
	profileUseCase(eco, &scriptedLoop{panics: true}, mem).StartProfile(ctx, cmd)
	cancel() // the job's context ends; the profile does not depend on it
	log.waitFor(t, "naokifile_profile: panic")

	// A finished run logs one summary line.
	log2 := newSyncLogger()
	cmd.Log = log2
	loop := &scriptedLoop{args: map[string]string{"run_test_verify": "go test ./..."}, result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone, IterationCount: 4}}
	mem.profileRes = interfaces.NaokifileRepositoryProfileResult{Sections: []interfaces.NaokifileProfileSectionResult{{Title: "Run, test, verify", Result: interfaces.NaokifileLessonResult{Written: true}}}}
	profileUseCase(&fakeEcosystems{head: "abc"}, loop, mem).StartProfile(context.Background(), cmd)
	line := log2.waitFor(t, "repository profile written")
	fields := map[string]any{}
	for _, ns := range line.Context {
		for k, v := range ns {
			fields[k] = v
		}
	}
	if fields["sections_written"] != 1 || fields["iterations"] != 4 || fields["trigger"] != "fast_path" {
		t.Fatalf("summary fields = %v", fields)
	}
	if _, ok := fields["seconds"]; !ok {
		t.Fatalf("summary has no duration: %v", fields)
	}

}
