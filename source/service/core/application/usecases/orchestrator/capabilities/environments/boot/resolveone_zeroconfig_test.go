package boot

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolvenaokifile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// zeroConfigShellSteps is a no-op WorkspaceShellStepsService (unused by resolveOne).
type zeroConfigShellSteps struct{}

func (zeroConfigShellSteps) Execute(context.Context, interfaces.WorkspaceShellStepsRequest) (interfaces.WorkspaceShellStepsResult, error) {
	return interfaces.WorkspaceShellStepsResult{}, nil
}

// stubNaokifileResolver lets a test drive what Resolve returns (or fails with).
type stubNaokifileResolver struct {
	resolveFn func(ctx context.Context, repoID string) (*resolvenaokifile.ResolvedFile, error)
}

func (s stubNaokifileResolver) Resolve(ctx context.Context, repoID string) (*resolvenaokifile.ResolvedFile, error) {
	return s.resolveFn(ctx, repoID)
}

func (s stubNaokifileResolver) ResolveWith(ctx context.Context, repoID string, _ resolvenaokifile.SourcePin) (*resolvenaokifile.ResolvedFile, error) {
	return s.resolveFn(ctx, repoID)
}

// stubRuntimeResolver returns an empty, fully-resolved runtime (no missing keys).
type stubRuntimeResolver struct{}

func (stubRuntimeResolver) AggregateDeclared(context.Context, string, string, string) (*declaredreqs.DeclaredView, error) {
	return nil, nil
}

func (stubRuntimeResolver) ResolveRuntime(context.Context, declaredreqs.ResolveRuntimeInput) (*declaredreqs.ResolvedRuntime, error) {
	return &declaredreqs.ResolvedRuntime{}, nil
}

// newResolveOneUseCase wires a UseCase whose repo has no evaluated image build and
// whose NAOKIFILE resolution fails — the exact "plain repo" shape zero-config must
// rescue in development.
func newResolveOneUseCase() *UseCase {
	return NewUseCase(
		Config{},
		&testutil.MockEnvironmentRepository{},
		&testutil.MockTicketRepository{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockVCSRepositoryLinkRepository{},
		&testutil.MockVCSInstallationRepository{
			GetByIDFn: func(context.Context, string) (*vcs.Installation, error) {
				return &vcs.Installation{ID: "inst-1", InstallationRID: "rid-1"}, nil
			},
		},
		&testutil.MockVCSProviderRegistry{
			ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return nil, nil },
		},
		&testutil.MockRepoImageBuildRepository{
			GetLatestFn: func(context.Context, string) (*repoimagebuild.Build, error) { return nil, nil },
		},
		stubNaokifileResolver{
			resolveFn: func(context.Context, string) (*resolvenaokifile.ResolvedFile, error) {
				return nil, errors.New("no naokifile in repo")
			},
		},
		&testutil.MockNaokifileParser{},
		stubRuntimeResolver{},
		&testutil.MockEnvironmentsProvider{},
		zeroConfigShellSteps{},
		nil,
	)
}

func repoAndLink() (vcs.Repository, vcs.RepositoryLink) {
	repo := vcs.Repository{ID: "repo-1", InstallationID: "inst-1", FullName: "acme/webapp"}
	link := vcs.RepositoryLink{ID: "link-1", RepositoryID: "repo-1", DefaultBranch: "main"}
	return repo, link
}

// TestResolveOne_DevZeroConfigFallback proves the unlock: a plain repo (no OCI
// image, no NAOKIFILE) resolves to a bootable workspace in development instead of
// being gated — with a synthesized NAOKIFILE on the universal base image and a
// published preview port.
func TestResolveOne_DevZeroConfigFallback(t *testing.T) {
	uc := newResolveOneUseCase()
	repo, link := repoAndLink()

	ws, gate, err := uc.resolveOne(context.Background(), "env-abc", "proj-1", link, repo, "ticket-1", variable.ValueTargetDevelopment)
	if err != nil {
		t.Fatalf("resolveOne: %v", err)
	}
	if gate != nil {
		t.Fatalf("development boot must not gate; got gate: %s", gate.Note)
	}
	if ws.Build != nil {
		t.Fatalf("zero-config must leave Build nil (boot on base image), got %+v", ws.Build)
	}
	if ws.Naoki.Image.Base != UniversalDevBaseImage {
		t.Fatalf("synthesized base = %q, want %q", ws.Naoki.Image.Base, UniversalDevBaseImage)
	}
	host, err := ws.Naoki.Image.PublishedHostPortForPrimary()
	if err != nil {
		t.Fatalf("published host port: %v", err)
	}
	if host < devHostPortLow || host >= devHostPortHigh {
		t.Fatalf("host port %d outside dev range [%d,%d)", host, devHostPortLow, devHostPortHigh)
	}
}

// TestResolveOne_ProductionStillGates proves the strict path is untouched: the same
// plain repo is gated (no error, terminal gate) on the production value target.
func TestResolveOne_ProductionStillGates(t *testing.T) {
	uc := newResolveOneUseCase()
	repo, link := repoAndLink()

	_, gate, err := uc.resolveOne(context.Background(), "env-abc", "proj-1", link, repo, "ticket-1", variable.ValueTargetProduction)
	if err != nil {
		t.Fatalf("resolveOne: %v", err)
	}
	if gate == nil {
		t.Fatal("production boot must gate a repo with no evaluated image")
	}
}
