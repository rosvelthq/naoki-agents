package promote

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// The fakes below embed their port interface so only the methods this flow
// actually calls need bodies; anything else would panic loudly rather than
// silently succeed.

type fakeRevisions struct {
	output.NaokifileRevisionRepository
	rev *naokifile.Revision
}

func (f fakeRevisions) Get(context.Context, string, string, string, string) (*naokifile.Revision, error) {
	return f.rev, nil
}

type fakeHeads struct {
	output.NaokifileHeadRepository
	head *naokifile.Head
}

func (f fakeHeads) Get(context.Context, string, string, string) (*naokifile.Head, error) {
	return f.head, nil
}

type fakeEvaluations struct {
	output.NaokifileEvaluationRepository
	evals []naokifile.Evaluation
}

func (f fakeEvaluations) List(context.Context, string, string, string) ([]naokifile.Evaluation, error) {
	return f.evals, nil
}

type promoStore struct {
	output.NaokifilePromotionRepository
	existing *output.NaokifilePromotion
	upserts  []output.NaokifilePromotion
}

func (f *promoStore) Get(context.Context, string, string, string, string) (*output.NaokifilePromotion, error) {
	return f.existing, nil
}

func (f *promoStore) Upsert(_ context.Context, p output.NaokifilePromotion) (*output.NaokifilePromotion, error) {
	if p.ID == "" {
		p.ID = "promotion-1"
	}
	f.upserts = append(f.upserts, p)
	stored := p
	return &stored, nil
}

// lastState reports the state of the most recent Upsert, which is what the row
// would look like in the database.
func (f *promoStore) lastState() string {
	if len(f.upserts) == 0 {
		return ""
	}
	return f.upserts[len(f.upserts)-1].State
}

type fakeRepos struct {
	output.VCSRepositoryRepository
}

func (fakeRepos) GetByID(context.Context, string) (*vcs.Repository, error) {
	return &vcs.Repository{
		ID:              "repo-1",
		FullName:        "rosvelthq/nsb-hourslogger-frontend",
		DefaultBranch:   "main",
		InstallationRID: "inst-rid",
	}, nil
}

type fakeLinks struct {
	output.VCSRepositoryLinkRepository
}

func (fakeLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	return []vcs.RepositoryLinkWithRepo{{
		Link:       vcs.RepositoryLink{RepositoryID: "repo-1", DefaultBranch: "main"},
		Repository: vcs.Repository{ID: "repo-1"},
	}}, nil
}

type fakeInstallations struct {
	output.VCSInstallationRepository
}

type fakeImageBuilds struct {
	output.RepoImageBuildRepository
}

func (fakeImageBuilds) GetLatest(context.Context, string) (*repoimagebuild.Build, error) {
	return &repoimagebuild.Build{Digest: "sha256:deadbeef"}, nil
}

type fakeParser struct {
	output.NaokifileParser
}

func (fakeParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	return naokifile.ParseResult{Naokifile: promotableDoc()}, nil
}

// fakeProvider records the calls promote makes and can fail CreateBranch the
// way GitHub does on a retry.
type fakeProvider struct {
	output.VCSProvider
	createBranchErr  error
	createBranchCall int
	createdPR        bool
}

func (p *fakeProvider) CreateBranch(context.Context, string, string, string, string) error {
	p.createBranchCall++
	return p.createBranchErr
}

func (p *fakeProvider) InstallationCloneURL(context.Context, string, string) (string, error) {
	return "https://x-access-token:tok@github.com/rosvelthq/nsb-hourslogger-frontend.git", nil
}

func (p *fakeProvider) ListOpenPullRequests(context.Context, string, string, output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	return nil, nil
}

func (p *fakeProvider) CreatePR(context.Context, string, string, vcs.CreatePRInput) (*vcs.PullRequest, error) {
	p.createdPR = true
	return &vcs.PullRequest{Number: 7, HTMLURL: "https://github.com/rosvelthq/nsb-hourslogger-frontend/pull/7"}, nil
}

type fakeRegistry struct {
	provider output.VCSProvider
}

func (f fakeRegistry) ForInstallation(context.Context, string) (output.VCSProvider, error) {
	return f.provider, nil
}

// fakeEnv answers every command successfully, so Publish reaches its end and the
// flow continues to the pull request.
type fakeEnv struct {
	output.Environment
	commands [][]string
}

func (e *fakeEnv) Exec(_ context.Context, command []string, _ string) (output.ExecResult, error) {
	e.commands = append(e.commands, command)
	switch {
	case len(command) == 3 && strings.Contains(command[2], "mktemp"):
		return output.ExecResult{Stdout: "/tmp/tmp.promote\n"}, nil
	case len(command) > 1 && command[1] == "ls-remote":
		// No remote branch yet: exercises the clone + checkout -b path.
		return output.ExecResult{Stdout: ""}, nil
	default:
		return output.ExecResult{Stdout: "abc123\n"}, nil
	}
}

type fakeGroup struct {
	output.EnvironmentsGroup
	env *fakeEnv
}

func (g *fakeGroup) Boot(context.Context, string, output.EnvironmentConfig) (output.Environment, error) {
	return g.env, nil
}
func (g *fakeGroup) Disconnect() error { return nil }

type fakeEnvProvider struct {
	output.EnvironmentsProvider
	group *fakeGroup
}

func (p *fakeEnvProvider) NewGroup() output.EnvironmentsGroup { return p.group }

func promotableDoc() naokifile.Naokifile {
	return naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "test",
		Image: naokifile.Image{
			Name:    "app",
			Base:    "alpine:3.20",
			Workdir: "/workspace",
			Build:   naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "true"}},
			naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "true"}},
		}},
	}
}

type harness struct {
	uc         *UseCase
	promotions *promoStore
	provider   *fakeProvider
	env        *fakeEnv
}

func newHarness(t *testing.T, createBranchErr error) *harness {
	t.Helper()
	rev := &naokifile.Revision{
		ID:                "019f8f79-aaaa-bbbb-cccc-ddddeeeeffff",
		DocumentHash:      "hash-1",
		BaseCommitSHA:     "basesha",
		NormalizedContent: []byte("COMPILER: \"1.0\"\n"),
	}
	head := &naokifile.Head{HeadRevisionID: rev.ID, Version: 1}
	evals := []naokifile.Evaluation{{
		RevisionID: rev.ID,
		Operation:  naokifile.OperationBuild,
		State:      naokifile.EvaluationStateReady,
	}}
	promotions := &promoStore{}
	provider := &fakeProvider{createBranchErr: createBranchErr}
	env := &fakeEnv{}

	uc := NewUseCase(
		fakeRevisions{rev: rev},
		fakeHeads{head: head},
		fakeEvaluations{evals: evals},
		promotions,
		fakeRepos{},
		fakeLinks{},
		fakeInstallations{},
		fakeRegistry{provider: provider},
		fakeImageBuilds{},
		&fakeEnvProvider{group: &fakeGroup{env: env}},
		fakeParser{},
		nil, // trackers: review ticket step stays off
		nil,
	)
	return &harness{uc: uc, promotions: promotions, provider: provider, env: env}
}

func command(t *testing.T) Command {
	t.Helper()
	return Command{
		OrganizationID:       "org-1",
		ProjectID:            "proj-1",
		RepositoryID:         "repo-1",
		RevisionID:           "019f8f79-aaaa-bbbb-cccc-ddddeeeeffff",
		RequestedByAccountID: "acct-1",
	}
}

func TestExecute_openesPullRequestOnCleanRun(t *testing.T) {
	h := newHarness(t, nil)

	res, err := h.uc.Execute(context.Background(), command(t))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res.Promotion == nil || res.Promotion.PullRequestURL == "" {
		t.Fatalf("expected a pull request url, got %+v", res.Promotion)
	}
	if h.promotions.lastState() != stateOpen {
		t.Fatalf("promotion should end OPEN, got %q", h.promotions.lastState())
	}
}

// Regression: a first attempt that created the branch and then died left the ref
// behind, and every later retry failed on GitHub's 422 "Reference already
// exists" — the promotion could never complete.
func TestExecute_retryAfterBranchAlreadyCreated(t *testing.T) {
	h := newHarness(t, output.ErrBranchAlreadyExists)

	if _, err := h.uc.Execute(context.Background(), command(t)); err != nil {
		t.Fatalf("an existing branch must not fail the promotion: %v", err)
	}
	if !h.provider.createdPR {
		t.Fatal("flow should have continued to open the pull request")
	}
	if h.promotions.lastState() != stateOpen {
		t.Fatalf("promotion should end OPEN, got %q", h.promotions.lastState())
	}
}

func TestExecute_realBranchFailureStillFails(t *testing.T) {
	h := newHarness(t, errors.New("403 forbidden"))

	if _, err := h.uc.Execute(context.Background(), command(t)); err == nil {
		t.Fatal("a genuine CreateBranch failure must still fail the promotion")
	}
	if h.promotions.lastState() != stateFailed {
		t.Fatalf("promotion should be recorded FAILED, got %q", h.promotions.lastState())
	}
}

// Regression: promote boots the repository's own image with an ephemeral volume
// at /workspace, which Docker pre-populates from the image. Cloning there fails
// for any repository that builds into /workspace.
func TestExecute_clonesOutsideTheWorkspaceMount(t *testing.T) {
	h := newHarness(t, nil)

	if _, err := h.uc.Execute(context.Background(), command(t)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var clone []string
	for _, cmd := range h.env.commands {
		if len(cmd) > 1 && cmd[0] == "git" && cmd[1] == "clone" {
			clone = cmd
		}
	}
	if clone == nil {
		t.Fatalf("no git clone ran; commands were %v", h.env.commands)
	}
	target := clone[len(clone)-1]
	if target == "/workspace" {
		t.Fatal("clone target must not be the workspace mount: it is pre-populated from the image")
	}
	if target != "/tmp/tmp.promote" {
		t.Fatalf("clone target should be the scratch dir, got %q", target)
	}
}
