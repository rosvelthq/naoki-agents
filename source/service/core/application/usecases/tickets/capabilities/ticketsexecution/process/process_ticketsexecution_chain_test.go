package process_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/services/environments/execworkspace"
	"naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/testutil"
	subject "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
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
			resp, err := f.execute()
			assertChainResult(t, tc.stage, "repo-1", resp, err)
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
			resp, err := f.execute()
			assertChainResult(t, tc.stage, "repo-2", resp, err)
			want := append(chainCalls("repo-1", 6), chainCalls("repo-2", tc.calls)...)
			if !reflect.DeepEqual(f.calls, want) {
				t.Fatalf("calls = %v, want %v", f.calls, want)
			}
			f.assertNoWork(t)

		})
	}
}

func TestExecute_ChainRepoOrder(t *testing.T) {
	f := newChainFixture(t, "", "", 2)
	_, err := f.execute()
	if err == nil || err.Error() != "ticket ticket: move running: after chain" {
		t.Fatalf("error = %v", err)
	}
	want := append(chainCalls("repo-1", 6), chainCalls("repo-2", 6)...)
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

func TestExecute_ChainPerJobOverrides(t *testing.T) {
	f := newChainFixture(t, "overrides", "", 2)
	_, err := f.execute()
	if err == nil || err.Error() != "ticket ticket: move running: after chain" {
		t.Fatalf("error = %v", err)
	}
	want := append(chainCalls("repo-1", 6), chainCalls("repo-2", 6)...)
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

func assertChainResult(t *testing.T, stage, repo string, resp subject.Response, err error) {
	t.Helper()
	want := chainError(stage, repo)
	var reason ticketexecution.StoppedReason
	switch stage {
	case "missing image", "failed image", "empty digest":
		reason = ticketexecution.StoppedReasonNoRepoImage
	case "resolve", "parse", "awaiting configuration":
		reason = ticketexecution.StoppedReasonSetupFailed
	}
	if reason == "" {
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		return
	}
	if err != nil || resp.FinalMessage != want || resp.Attempt.StoppedReason != reason || resp.Attempt.Status != ticketexecution.StatusFailed || resp.JobID != "job" || len(resp.Outcomes) != 0 || len(resp.PublishRoutes) != 0 {
		t.Fatalf("response = %+v, error = %v, want gate %q (%s)", resp, err, want, reason)
	}
}

type chainFixture struct {
	calls   []string
	effects []string
	execute func() (subject.Response, error)
}

func (f *chainFixture) assertNoWork(t *testing.T) {
	t.Helper()
	if len(f.effects) != 0 {
		t.Fatalf("unexpected ticket moves/provisioning/image writes: %v", f.effects)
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
		if in.ProjectID != "project" || in.TicketID != "ticket" || in.ValueTarget != "development" || in.PerJobOverrides == nil {
			t.Fatalf("runtime input = %+v", in)
		}
		if stage == "overrides" {
			if in.RepositoryID == "repo-1" {
				in.PerJobOverrides["CHAIN_OVERRIDE"] = "preserved"
			} else if in.PerJobOverrides["CHAIN_OVERRIDE"] != "preserved" {
				t.Fatalf("per-job overrides were not preserved: %v", in.PerJobOverrides)
			}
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
	provider := &testutil.MockEcosystem{ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
		f.effects = append(f.effects, "provision")
		return ecosystem.Provisioned{}, errors.New("unexpected provision")
	}}
	uc := subject.NewUseCase(provider, nil, nil, nil, tickets, trackers, links,
		execworkspace.NewService(installations, providers, builds, resolver, parser, projects), nil, nil, parser, nil,
		broadcastutil.NoopBroadcast, nil, nil, nil, nil, nil, chainMove{f}, nil, nil)
	f.execute = func() (subject.Response, error) {
		return uc.Execute(context.Background(), subject.Command{JobID: "job", TicketID: "ticket"})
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

type chainMove struct{ f *chainFixture }

func (m chainMove) Move(context.Context, string, ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	m.f.effects = append(m.f.effects, "move running")
	return nil, errors.New("after chain")
}
