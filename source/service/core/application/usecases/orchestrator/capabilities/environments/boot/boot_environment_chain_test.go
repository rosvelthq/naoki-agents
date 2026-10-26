package boot_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/environments/environmentimages"
	"naokiagents/service/core/application/services/environments/execworkspace"
	"naokiagents/service/core/application/services/jobdispatch"
	subject "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

var chainSteps = []string{"installation", "provider", "image", "resolve", "parse", "runtime"}

func chainCalls(repo string, count int) []string {
	var calls []string
	for _, step := range chainSteps[:count] {
		calls = append(calls, repo+":"+step)
	}
	return calls
}

func chainError(stage, repo string) string {
	switch stage {
	case "installation":
		return "get installation " + repo + ": installation failed"
	case "nil installation":
		return "installation " + repo + " not found"
	case "provider":
		return "vcs provider: provider failed"
	case "image":
		return "repo image lookup acme/" + repo + ": image failed"
	case "missing image", "failed image", "empty digest":
		return "no succeeded repo image build for acme/" + repo
	case "resolve":
		return "resolve naokifile for acme/" + repo + ": resolve failed"
	case "parse":
		return "parse naokifile for acme/" + repo + ": parse failed"
	case "runtime":
		return "resolve runtime env for acme/" + repo + ": runtime failed"
	case "awaiting configuration":
		return "awaiting_configuration for acme/" + repo + ": missing_secrets=[secret] unbound_envs=[ENV]"
	}
	return ""
}

func TestExecute_ChainErrorPrecedence(t *testing.T) {
	for _, tc := range []struct {
		stage string
		calls int
	}{
		{"installation", 1}, {"nil installation", 1}, {"provider", 2}, {"image", 3},
		{"missing image", 3}, {"failed image", 3}, {"empty digest", 3}, {"resolve", 4},
		{"parse", 5}, {"runtime", 6}, {"awaiting configuration", 6},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			f := newChainFixture(t, tc.stage, "repo-1", 1)
			err := f.execute()
			if err == nil || err.Error() != chainError(tc.stage, "repo-1") {
				t.Fatalf("error = %v, want %q", err, chainError(tc.stage, "repo-1"))
			}
			if want := chainCalls("repo-1", tc.calls); !reflect.DeepEqual(f.calls, want) {
				t.Fatalf("calls = %v, want %v", f.calls, want)
			}
			f.assertNoWork(t)
		})
	}
}

func TestExecute_ChainGateOnSecondRepo(t *testing.T) {
	for _, tc := range []struct {
		stage string
		calls int
	}{
		{"missing image", 3}, {"failed image", 3}, {"empty digest", 3}, {"resolve", 4}, {"parse", 5}, {"awaiting configuration", 6},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			f := newChainFixture(t, tc.stage, "repo-2", 2)
			err := f.execute()
			if err == nil || err.Error() != chainError(tc.stage, "repo-2") {
				t.Fatalf("error = %v, want %q", err, chainError(tc.stage, "repo-2"))
			}
			want := append(chainCalls("repo-1", 6), chainCalls("repo-2", tc.calls)...)
			if !reflect.DeepEqual(f.calls, want) {
				t.Fatalf("calls = %v, want %v", f.calls, want)
			}
			f.assertNoWork(t)
			// Boot records its existing preparation and terminal error bookkeeping on a gate.
			if want := []environment.Phase{environment.PhasePreparing, ""}; !reflect.DeepEqual(f.envs.PhasesRecorded, want) {
				t.Fatalf("phases = %v, want %v", f.envs.PhasesRecorded, want)
			}
			if len(f.updates) != 1 || f.updates[0].Status != environment.StatusError || f.updates[0].LastError != err.Error() || f.updates[0].CPUMillis != nil || len(f.envs.EndpointsRecorded) != 0 {
				t.Fatalf("unexpected environment writes: %+v endpoints=%v", f.updates, f.envs.EndpointsRecorded)
			}
		})
	}
}

func TestExecute_ChainRepoOrder(t *testing.T) {
	f := newChainFixture(t, "", "", 2)
	err := f.execute()
	if err == nil || err.Error() != "reserve environment resources: after chain" {
		t.Fatalf("error = %v", err)
	}
	want := append(chainCalls("repo-1", 6), chainCalls("repo-2", 6)...)
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

type chainFixture struct {
	calls   []string
	effects []string
	execute func() error
	envs    *testutil.MockEnvironmentRepository
	updates []environment.Environment
}

func (f *chainFixture) assertNoWork(t *testing.T) {
	t.Helper()
	if len(f.effects) != 0 {
		t.Fatalf("unexpected provisioning/image writes/jobs: %v", f.effects)
	}
}

func newChainFixture(t *testing.T, stage, failRepo string, count int) *chainFixture {
	t.Helper()
	f := &chainFixture{}
	record := func(repo, step string) bool { f.calls = append(f.calls, repo+":"+step); return repo == failRepo }
	tickets := &testutil.MockTicketRepository{GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
		return &ticket.Ticket{ID: "ticket", TicketTrackerID: "tracker"}, nil
	}}
	trackers := &testutil.MockTicketTrackerRepository{GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
		return &tickettracker.TicketTracker{ProjectID: "project", OrganizationID: "org"}, nil
	}}
	links := &testutil.MockVCSRepositoryLinkRepository{ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
		var rows []vcs.RepositoryLinkWithRepo
		for i := 1; i <= count; i++ {
			id := fmt.Sprintf("repo-%d", i)
			rows = append(rows, vcs.RepositoryLinkWithRepo{Link: vcs.RepositoryLink{ID: "link-" + id}, Repository: vcs.Repository{ID: id, FullName: "acme/" + id, InstallationID: id}})
		}
		return rows, nil
	}}
	installations := &testutil.MockVCSInstallationRepository{GetByIDFn: func(_ context.Context, id string) (*vcs.Installation, error) {
		fail := record(id, "installation")
		if fail && stage == "installation" {
			return nil, errors.New("installation failed")
		}
		if fail && stage == "nil installation" {
			return nil, nil
		}
		return &vcs.Installation{InstallationRID: id}, nil
	}}
	providers := &testutil.MockVCSProviderRegistry{ForInstallationFn: func(_ context.Context, id string) (output.VCSProvider, error) {
		if record(id, "provider") && stage == "provider" {
			return nil, errors.New("provider failed")
		}
		return &testutil.MockVCSProvider{}, nil
	}}
	builds := &chainBuilds{f: f, latest: func(_ context.Context, id string) (*repoimagebuild.Build, error) {
		fail := record(id, "image")
		if fail && stage == "image" {
			return nil, errors.New("image failed")
		}
		if fail && stage == "missing image" {
			return nil, nil
		}
		build := &repoimagebuild.Build{RepositoryID: id, Status: repoimagebuild.StatusSucceeded, Digest: "sha256:abc"}
		if fail && stage == "failed image" {
			build.Status = repoimagebuild.StatusFailed
		}
		if fail && stage == "empty digest" {
			build.Digest = ""
		}
		return build, nil
	}}
	resolver := chainFileResolver{resolve: func(_ context.Context, id string) (*interfaces.ResolvedFile, error) {
		if record(id, "resolve") && stage == "resolve" {
			return nil, errors.New("resolve failed")
		}
		return &interfaces.ResolvedFile{Content: []byte(id)}, nil
	}}
	parser := &testutil.MockNaokifileParser{ParseFn: func(_ context.Context, b []byte) (naokifile.ParseResult, error) {
		if record(string(b), "parse") && stage == "parse" {
			return naokifile.ParseResult{}, errors.New("parse failed")
		}
		return naokifile.ParseResult{}, nil
	}}
	projects := chainProjects{resolve: func(_ context.Context, in interfaces.ResolveRuntimeInput) (*interfaces.ResolvedRuntime, error) {
		if in.ProjectID != "project" || in.TicketID != "ticket" || in.ValueTarget != "development" {
			t.Fatalf("runtime input = %+v", in)
		}
		fail := record(in.RepositoryID, "runtime")
		if fail && stage == "runtime" {
			return nil, errors.New("runtime failed")
		}
		if fail && stage == "awaiting configuration" {
			return &interfaces.ResolvedRuntime{UnresolvedRefs: []string{"secret"}, UnboundEnvVars: []string{"ENV"}}, nil
		}
		return &interfaces.ResolvedRuntime{}, nil
	}}
	queue := &testutil.MockJobQueue{EnqueueFn: func(_ context.Context, j job.Job) (job.Job, error) {
		f.effects = append(f.effects, "enqueue")
		return j, nil
	}}
	images := environmentimages.NewService(&testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) {
		f.effects = append(f.effects, "image resolve")
		return "", false, errors.New("after chain")
	}}, builds, queue, jobdispatch.New(queue, nil))
	envs := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(context.Context, string) (*environment.Environment, error) {
			return &environment.Environment{ID: "env", TicketID: "ticket", Status: environment.StatusBooting}, nil
		},
		UpdateFn: func(_ context.Context, row environment.Environment) error {
			f.updates = append(f.updates, row)
			return errors.New("after chain")
		},
	}
	f.envs = envs
	eco := &testutil.MockEcosystem{ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
		f.effects = append(f.effects, "provision")
		return ecosystem.Provisioned{}, nil
	}}
	uc := subject.NewUseCase(subject.Config{}, envs, tickets, trackers, links, execworkspace.NewService(installations, providers, builds, resolver, parser, projects), eco, stubShellSteps{}, nil, images)
	f.execute = func() error {
		_, err := uc.Execute(context.Background(), subject.Command{EnvironmentID: "env"})
		return err
	}
	return f
}

type chainFileResolver struct {
	resolve func(context.Context, string) (*interfaces.ResolvedFile, error)
}

func (f chainFileResolver) Resolve(ctx context.Context, id string) (*interfaces.ResolvedFile, error) {
	return f.resolve(ctx, id)
}

type chainProjects struct {
	interfaces.ProjectsService
	resolve func(context.Context, interfaces.ResolveRuntimeInput) (*interfaces.ResolvedRuntime, error)
}

func (f chainProjects) ResolveRuntime(ctx context.Context, in interfaces.ResolveRuntimeInput) (*interfaces.ResolvedRuntime, error) {
	return f.resolve(ctx, in)
}

type chainBuilds struct {
	output.RepoImageBuildRepository
	f      *chainFixture
	latest func(context.Context, string) (*repoimagebuild.Build, error)
}

func (b *chainBuilds) GetLatest(ctx context.Context, id string) (*repoimagebuild.Build, error) {
	return b.latest(ctx, id)
}
func (b *chainBuilds) Upsert(context.Context, repoimagebuild.Build) (*repoimagebuild.Build, error) {
	b.f.effects = append(b.f.effects, "image upsert")
	return nil, nil
}
func (b *chainBuilds) MarkSucceeded(context.Context, string, string) error {
	b.f.effects = append(b.f.effects, "image succeeded")
	return nil
}
func (b *chainBuilds) MarkFailed(context.Context, string, string) error {
	b.f.effects = append(b.f.effects, "image failed")
	return nil
}
func (b *chainBuilds) UpdateSmoke(context.Context, string, repoimagebuild.SmokeUpdate) error {
	b.f.effects = append(b.f.effects, "image smoke")
	return nil
}
