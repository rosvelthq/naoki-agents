package boot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/environments/environmentimages"
	"naokiagents/service/core/application/services/environments/execworkspace"
	"naokiagents/service/core/application/services/jobdispatch"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

func TestExecute_RecordsBootPhaseSequenceOnSuccess(t *testing.T) {
	expires := time.Now().Add(59*time.Minute + 30*time.Second)
	envRepo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{
				ID: id, TicketID: "tkt-1", ProjectID: "proj-1",
				Status:    domainenvironment.StatusBooting,
				ExpiresAt: &expires,
			}, nil
		},
	}
	uc := newPhaseBootUseCase(envRepo, &testutil.MockEcosystem{
		Decl: ecosystem.Declaration{Driver: "test", Capabilities: []ecosystem.Capability{
			ecosystem.CapBridgeNet, ecosystem.CapBootCommand, ecosystem.CapPublishedPorts, ecosystem.CapTTL,
		}},
		ProvisionFunc: func(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
			if spec.TTL != 60*time.Minute {
				t.Fatalf("spec ttl = %s, want 60m from expires_at", spec.TTL)
			}
			units := make([]ecosystem.ProvisionedUnit, 0, len(spec.Units))
			for _, u := range spec.Units {
				units = append(units, ecosystem.ProvisionedUnit{
					Name: u.Name,
					Ref:  ecosystem.UnitRef("ref-" + u.Name),
					Address: ecosystem.Address{
						Ports: []ecosystem.PortBinding{{UnitPort: 8080, PublishedPort: 18080}},
					},
				})
			}
			return ecosystem.Provisioned{Ref: ecosystem.EcosystemRef("eco-1"), Units: units}, nil
		},
		ExecFunc: bootExecSuccess,
	})

	_, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := []domainenvironment.Phase{
		domainenvironment.PhasePreparing,
		domainenvironment.PhaseProvisioning,
		domainenvironment.PhaseCloning,
		domainenvironment.PhaseInstalling,
		domainenvironment.PhaseStarting,
		domainenvironment.PhaseWaiting,
		"",
	}
	if len(envRepo.PhasesRecorded) != len(want) {
		t.Fatalf("phases = %v, want %v", envRepo.PhasesRecorded, want)
	}
	for i := range want {
		if envRepo.PhasesRecorded[i] != want[i] {
			t.Fatalf("phase[%d] = %q, want %q (full %v)", i, envRepo.PhasesRecorded[i], want[i], envRepo.PhasesRecorded)
		}
	}
}

func TestExecute_ClearsPhaseOnFailure(t *testing.T) {
	envRepo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{
				ID: id, TicketID: "tkt-1", ProjectID: "proj-1",
				Status: domainenvironment.StatusBooting,
			}, nil
		},
	}
	uc := newPhaseBootUseCase(envRepo, &testutil.MockEcosystem{
		ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
			return ecosystem.Provisioned{}, errors.New("provision failed")
		},
	})

	_, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"})
	if err == nil {
		t.Fatal("expected error")
	}
	phases := envRepo.PhasesRecorded
	if len(phases) == 0 {
		t.Fatal("expected at least one phase before failure")
	}
	if phases[len(phases)-1] != "" {
		t.Fatalf("last phase = %q, want cleared", phases[len(phases)-1])
	}
}

func TestRemainingEnvironmentTTLClampsAndCeils(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name    string
		expires *time.Time
		want    time.Duration
	}{
		{name: "no expiry leaves the provider default", want: 0},
		{name: "expired clamps to one minute", expires: timePtr(now.Add(-time.Hour)), want: time.Minute},
		{name: "partial minute rounds up", expires: timePtr(now.Add(time.Minute + time.Second)), want: 2 * time.Minute},
		{name: "over a day clamps to one day", expires: timePtr(now.Add(48 * time.Hour)), want: 24 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := remainingEnvironmentTTL(tc.expires, now); got != tc.want {
				t.Fatalf("ttl = %s, want %s", got, tc.want)
			}
		})
	}
}

func timePtr(value time.Time) *time.Time { return &value }

func newPhaseBootUseCase(envRepo *testutil.MockEnvironmentRepository, eco *testutil.MockEcosystem, buildRepositories ...*testutil.MockRepoImageBuildRepository) *UseCase {
	nf := naokifile.Naokifile{
		Image: naokifile.Image{Ports: []string{"8080:8080"}},
		Workflows: naokifile.Workflows{
			Scripts: map[string]naokifile.Script{
				naokifile.SetupScriptName: naokifile.Script{{Kind: naokifile.ActionRun, Run: "echo setup"}},
				naokifile.RunScriptName:   naokifile.Script{{Kind: naokifile.ActionRun, Run: "echo run"}},
			},
		},
	}
	provider := &testutil.MockVCSProvider{
		InstallationCloneURLFn: func(context.Context, string, string) (string, error) {
			return "https://github.com/acme/repo.git", nil
		},
		CreatePRFn: func(context.Context, string, string, vcs.CreatePRInput) (*vcs.PullRequest, error) {
			return &vcs.PullRequest{}, nil
		},
	}
	builds := phaseImageBuilds()
	if len(buildRepositories) > 0 {
		builds = buildRepositories[0]
	}
	return NewUseCase(
		Config{EnvironmentDomain: "localhost", PublicBaseURL: "http://localhost", ReadinessTimeout: time.Second},
		envRepo,
		&testutil.MockTicketRepository{
			GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
				return &ticket.Ticket{ID: "tkt-1", TicketTrackerID: "trk-1"}, nil
			},
		},
		&testutil.MockTicketTrackerRepository{
			GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
				return &tickettracker.TicketTracker{ID: "trk-1", ProjectID: "proj-1"}, nil
			},
		},
		&testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{{
					Link: vcs.RepositoryLink{ID: "link-1", DefaultBranch: "main"},
					Repository: vcs.Repository{
						ID: "repo-1", FullName: "acme/repo", InstallationID: "inst-1",
					},
				}}, nil
			},
		},
		execworkspace.NewService(
			&testutil.MockVCSInstallationRepository{
				GetByIDFn: func(context.Context, string) (*vcs.Installation, error) {
					return &vcs.Installation{ID: "inst-1", InstallationRID: "rid-1"}, nil
				},
			},
			&testutil.MockVCSProviderRegistry{
				ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) {
					return provider, nil
				},
			},
			builds,
			phaseStubWorkspace{},
			&testutil.MockNaokifileParser{
				ParseFn: func(context.Context, []byte) (naokifile.ParseResult, error) {
					return naokifile.ParseResult{Naokifile: nf}, nil
				},
			},
			phaseStubProjects{}),
		eco,
		phaseStubShellSteps{},
		nil,
		environmentimages.NewService(&testutil.MockImageBuilder{}, builds, &testutil.MockJobQueue{}, jobdispatch.New(&testutil.MockJobQueue{}, nil)),
	)
}

func bootExecSuccess(_ context.Context, _ ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	line := strings.Join(cmd.Argv, " ")
	script := cmd.Argv[len(cmd.Argv)-1]
	switch {
	case strings.Contains(script, "probe_port=$(printf"):
		return ecosystem.ExecResult{Stdout: "wildcard\n"}, nil
	case strings.Contains(script, "/tmp/naoki-run.status"):
		return ecosystem.ExecResult{Stdout: "running\n"}, nil
	case strings.Contains(line, "ls-remote"):
		return ecosystem.ExecResult{Stdout: ""}, nil
	default:
		return ecosystem.ExecResult{ExitCode: 0}, nil
	}
}

type phaseStubWorkspace struct{}

func (phaseStubWorkspace) Resolve(context.Context, string) (*interfaces.ResolvedFile, error) {
	return &interfaces.ResolvedFile{}, nil
}

type phaseStubProjects struct{}

func (phaseStubProjects) AggregateDeclared(context.Context, string, string, string) (*interfaces.DeclaredView, error) {
	return &interfaces.DeclaredView{}, nil
}

func (phaseStubProjects) ResolveRuntime(context.Context, interfaces.ResolveRuntimeInput) (*interfaces.ResolvedRuntime, error) {
	return &interfaces.ResolvedRuntime{EnvValues: map[string]string{}}, nil
}

type phaseStubShellSteps struct{}

func (phaseStubShellSteps) Execute(context.Context, interfaces.WorkspaceShellStepsRequest) (interfaces.WorkspaceShellStepsResult, error) {
	return interfaces.WorkspaceShellStepsResult{ExitCode: 0}, nil
}

func phaseImageBuilds() *testutil.MockRepoImageBuildRepository {
	return &testutil.MockRepoImageBuildRepository{
		GetLatestFn: func(context.Context, string) (*repoimagebuild.Build, error) {
			return &repoimagebuild.Build{
				Status: repoimagebuild.StatusSucceeded,
				Digest: "sha256:deadbeef",
			}, nil
		},
	}
}
