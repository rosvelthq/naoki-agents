package get_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/workspace/resources/naokifiles/get"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type stubDrafts struct {
	snap interfaces.NaokifileSnapshot
}

func (s *stubDrafts) GetSnapshot(context.Context, interfaces.NaokifileGetSnapshotRequest) (interfaces.NaokifileSnapshot, error) {
	return s.snap, nil
}
func (s *stubDrafts) Save(context.Context, interfaces.NaokifileSaveDraftRequest) (interfaces.NaokifileSnapshot, error) {
	return interfaces.NaokifileSnapshot{}, errors.New("unused")
}
func (s *stubDrafts) AcceptProposal(context.Context, interfaces.NaokifileProposalDecisionRequest) (interfaces.NaokifileSnapshot, error) {
	return interfaces.NaokifileSnapshot{}, errors.New("unused")
}
func (s *stubDrafts) RejectProposal(context.Context, interfaces.NaokifileProposalDecisionRequest) (naokifile.Revision, error) {
	return naokifile.Revision{}, errors.New("unused")
}
func (s *stubDrafts) Discard(context.Context, interfaces.NaokifileDiscardDraftRequest) (interfaces.NaokifileSnapshot, error) {
	return interfaces.NaokifileSnapshot{}, errors.New("unused")
}
func (s *stubDrafts) SyncRepoBlob(context.Context, interfaces.NaokifileSyncRepoBlobRequest) (interfaces.NaokifileSnapshot, error) {
	return interfaces.NaokifileSnapshot{}, errors.New("unused")
}
func (s *stubDrafts) Propose(context.Context, interfaces.NaokifileProposeRequest) (naokifile.Revision, error) {
	return naokifile.Revision{}, errors.New("unused")
}

type stubLinks struct {
	rows []vcs.RepositoryLinkWithRepo
}

func (s *stubLinks) Create(context.Context, vcs.RepositoryLink) (string, error) {
	return "", errors.New("unused")
}
func (s *stubLinks) GetByID(context.Context, string) (*vcs.RepositoryLink, error) {
	return nil, errors.New("unused")
}
func (s *stubLinks) ListByProject(context.Context, string) ([]vcs.RepositoryLink, error) {
	return nil, errors.New("unused")
}
func (s *stubLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	return s.rows, nil
}
func (s *stubLinks) Remove(context.Context, string) error { return errors.New("unused") }
func (s *stubLinks) ExistsByProjectAndRepository(context.Context, string, string) (bool, error) {
	return false, errors.New("unused")
}
func (s *stubLinks) GetProjectIDByRepositoryID(context.Context, string) (string, error) {
	return "", errors.New("unused")
}
func (s *stubLinks) UpdateDefaultBranch(context.Context, string, string) error {
	return errors.New("unused")
}

type stubRepos struct {
	repo *vcs.Repository
}

func (s *stubRepos) GetByID(context.Context, string) (*vcs.Repository, error) { return s.repo, nil }
func (s *stubRepos) GetByInstallationAndRID(context.Context, string, int64) (*vcs.Repository, error) {
	return nil, errors.New("unused")
}
func (s *stubRepos) Upsert(context.Context, vcs.Repository) (*vcs.Repository, error) {
	return nil, errors.New("unused")
}
func (s *stubRepos) ListByInstallation(context.Context, string) ([]vcs.Repository, error) {
	return nil, errors.New("unused")
}

type stubInstallations struct {
	inst *vcs.Installation
}

func (s *stubInstallations) Upsert(context.Context, vcs.Installation) (string, error) {
	return "", errors.New("unused")
}
func (s *stubInstallations) GetByID(context.Context, string) (*vcs.Installation, error) {
	return s.inst, nil
}
func (s *stubInstallations) GetByInstallationRID(context.Context, vcs.ProviderKind, string) (*vcs.Installation, error) {
	return nil, errors.New("unused")
}
func (s *stubInstallations) Remove(context.Context, string) error { return errors.New("unused") }

type stubBlobs struct {
	blob *output.NaokifileBlob
	err  error
}

func (s *stubBlobs) Get(context.Context, vcs.Repository) (*output.NaokifileBlob, error) {
	return s.blob, s.err
}

func TestExecute_enrichesRepositoryAndRepoBlob(t *testing.T) {
	uc := get.NewUseCase(
		&stubDrafts{},
		&stubLinks{rows: []vcs.RepositoryLinkWithRepo{{
			Link:       vcs.RepositoryLink{RepositoryID: "repo-1", DefaultBranch: "main", ProjectID: "proj-1"},
			Repository: vcs.Repository{ID: "repo-1", FullName: "acme/widgets", InstallationID: "inst-1"},
		}}},
		&stubRepos{repo: &vcs.Repository{ID: "repo-1", FullName: "acme/widgets", InstallationRID: "99", DefaultBranch: "main"}},
		&stubInstallations{inst: &vcs.Installation{ID: "inst-1", Provider: vcs.ProviderGitHub}},
		&stubBlobs{blob: &output.NaokifileBlob{
			Content:     []byte("version: 1\n"),
			Branch:      "main",
			CommitSHA:   "abc123",
			ContentHash: "hash",
		}},
		nil,
		nil,
	)

	resp, err := uc.Execute(context.Background(), get.Command{
		NaokifileScope: interfaces.NaokifileScope{
			OrganizationID: "org-1",
			ProjectID:      "proj-1",
			RepositoryID:   "repo-1",
		},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.Snapshot.Repository == nil || resp.Snapshot.Repository.FullName != "acme/widgets" {
		t.Fatalf("repository context = %+v", resp.Snapshot.Repository)
	}
	if resp.Snapshot.Repository.Provider != "GITHUB" || resp.Snapshot.Repository.Branch != "main" {
		t.Fatalf("provider/branch = %+v", resp.Snapshot.Repository)
	}
	if !resp.Snapshot.BlobFound || string(resp.Snapshot.BlobContent) != "version: 1\n" {
		t.Fatalf("blob = found=%v content=%q", resp.Snapshot.BlobFound, resp.Snapshot.BlobContent)
	}
	if resp.Snapshot.Repository.HeadCommitSHA != "abc123" {
		t.Fatalf("head commit = %q", resp.Snapshot.Repository.HeadCommitSHA)
	}
}

func TestExecute_attachesBlobAsBaselineWhenDraftExists(t *testing.T) {
	uc := get.NewUseCase(
		&stubDrafts{snap: interfaces.NaokifileSnapshot{
			Revision: &naokifile.Revision{ID: "rev-1", AuthoredContent: []byte("version: 2\n")},
		}},
		&stubLinks{rows: []vcs.RepositoryLinkWithRepo{{
			Link:       vcs.RepositoryLink{RepositoryID: "repo-1", DefaultBranch: "main", ProjectID: "proj-1"},
			Repository: vcs.Repository{ID: "repo-1", FullName: "acme/widgets", InstallationID: "inst-1"},
		}}},
		&stubRepos{repo: &vcs.Repository{ID: "repo-1", FullName: "acme/widgets", InstallationRID: "99", DefaultBranch: "main"}},
		&stubInstallations{inst: &vcs.Installation{ID: "inst-1", Provider: vcs.ProviderGitHub}},
		&stubBlobs{blob: &output.NaokifileBlob{
			Content:     []byte("version: 1\n"),
			Branch:      "main",
			CommitSHA:   "abc123",
			ContentHash: "hash",
		}},
		nil,
		nil,
	)

	resp, err := uc.Execute(context.Background(), get.Command{
		NaokifileScope: interfaces.NaokifileScope{
			OrganizationID: "org-1",
			ProjectID:      "proj-1",
			RepositoryID:   "repo-1",
		},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.Snapshot.Revision == nil || resp.Snapshot.Revision.ID != "rev-1" {
		t.Fatalf("draft revision must stay effective, got %+v", resp.Snapshot.Revision)
	}
	if !resp.Snapshot.BlobFound || string(resp.Snapshot.BlobContent) != "version: 1\n" {
		t.Fatalf("baseline blob = found=%v content=%q", resp.Snapshot.BlobFound, resp.Snapshot.BlobContent)
	}
}

func TestExecute_missingBlobStillReturnsContext(t *testing.T) {
	uc := get.NewUseCase(
		&stubDrafts{},
		&stubLinks{rows: []vcs.RepositoryLinkWithRepo{{
			Link:       vcs.RepositoryLink{RepositoryID: "repo-1", DefaultBranch: "develop"},
			Repository: vcs.Repository{ID: "repo-1", FullName: "acme/widgets", InstallationID: "inst-1"},
		}}},
		&stubRepos{repo: &vcs.Repository{ID: "repo-1", FullName: "acme/widgets", InstallationRID: "99"}},
		&stubInstallations{inst: &vcs.Installation{ID: "inst-1", Provider: vcs.ProviderGitHub}},
		&stubBlobs{err: output.ErrNaokifileBlobNotFound},
		nil,
		nil,
	)

	resp, err := uc.Execute(context.Background(), get.Command{
		NaokifileScope: interfaces.NaokifileScope{
			OrganizationID: "org-1",
			ProjectID:      "proj-1",
			RepositoryID:   "repo-1",
		},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.Snapshot.BlobFound {
		t.Fatal("expected no blob")
	}
	if resp.Snapshot.Repository.FullName != "acme/widgets" || resp.Snapshot.Repository.Branch != "develop" {
		t.Fatalf("repository = %+v", resp.Snapshot.Repository)
	}
}

type stubEvaluations struct {
	items []naokifile.Evaluation
	err   error
}

func (s *stubEvaluations) Create(context.Context, naokifile.Evaluation) (*naokifile.Evaluation, error) {
	return nil, errors.New("unused")
}
func (s *stubEvaluations) Get(context.Context, string, string, string, string) (*naokifile.Evaluation, error) {
	return nil, errors.New("unused")
}
func (s *stubEvaluations) List(context.Context, string, string, string) ([]naokifile.Evaluation, error) {
	return s.items, s.err
}
func (s *stubEvaluations) Transition(context.Context, naokifile.Evaluation, naokifile.EvaluationState, int64) (*naokifile.Evaluation, error) {
	return nil, errors.New("unused")
}

type stubParser struct {
	parsed naokifile.Naokifile
	err    error
}

func (s *stubParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	if s.err != nil {
		return naokifile.ParseResult{}, s.err
	}
	return naokifile.ParseResult{Naokifile: s.parsed}, nil
}
func (s *stubParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, errors.New("unused") }

// validDoc is the minimum document naokifile.Validate accepts.
func validDoc(withCheck bool) naokifile.Naokifile {
	scripts := map[string]naokifile.Script{
		naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "true"}},
		naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "true"}},
	}
	if withCheck {
		scripts["CHECK"] = naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}
	}
	return naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: naokifile.Image{
			Name: "naoki/x", Base: "alpine:3.20", Workdir: "/app", Cmd: []string{"sh"},
			Build:  naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
			Verify: naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
		},
		Workflows: naokifile.Workflows{Scripts: scripts},
	}
}

func promotabilitySubject(evals []naokifile.Evaluation, doc naokifile.Naokifile) *get.UseCase {
	return get.NewUseCase(
		&stubDrafts{snap: interfaces.NaokifileSnapshot{
			Revision: &naokifile.Revision{ID: "rev-1"},
			Head:     &naokifile.Head{HeadRevisionID: "rev-1"},
		}},
		&stubLinks{},
		&stubRepos{},
		&stubInstallations{},
		nil,
		&stubEvaluations{items: evals},
		&stubParser{parsed: doc},
	)
}

func runPromotability(t *testing.T, uc *get.UseCase) interfaces.NaokifileSnapshot {
	t.Helper()
	resp, err := uc.Execute(context.Background(), get.Command{
		NaokifileScope: interfaces.NaokifileScope{
			OrganizationID: "org-1", ProjectID: "proj-1", RepositoryID: "repo-1",
		},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return resp.Snapshot
}

func TestExecute_promotableAfterBuildReady(t *testing.T) {
	snap := runPromotability(t, promotabilitySubject(
		[]naokifile.Evaluation{{
			RevisionID: "rev-1",
			Operation:  naokifile.OperationBuild,
			State:      naokifile.EvaluationStateReady,
		}},
		validDoc(false),
	))

	if !snap.Promotable {
		t.Fatalf("BUILD READY must enable Publish; blocked by %q", snap.PromotionBlockedReason)
	}
	if snap.PromotionBlockedReason != "" {
		t.Fatalf("no reason expected, got %q", snap.PromotionBlockedReason)
	}
}

func TestExecute_notPromotableWithoutBuild(t *testing.T) {
	snap := runPromotability(t, promotabilitySubject(nil, validDoc(false)))

	if snap.Promotable {
		t.Fatal("no BUILD evaluation must block Publish")
	}
	if snap.PromotionBlockedReason != "Run Build to READY before publishing." {
		t.Fatalf("reason = %q", snap.PromotionBlockedReason)
	}
}

func TestExecute_checkWorkflowAlsoRequiresSmoke(t *testing.T) {
	buildOnly := []naokifile.Evaluation{{
		RevisionID: "rev-1",
		Operation:  naokifile.OperationBuild,
		State:      naokifile.EvaluationStateReady,
	}}

	snap := runPromotability(t, promotabilitySubject(buildOnly, validDoc(true)))
	if snap.Promotable {
		t.Fatal("a CHECK workflow must also require SMOKE")
	}
	if snap.PromotionBlockedReason != "Run Build and Verify to READY before publishing." {
		t.Fatalf("reason = %q", snap.PromotionBlockedReason)
	}

	withSmoke := append(buildOnly, naokifile.Evaluation{
		RevisionID: "rev-1",
		Operation:  naokifile.OperationSmoke,
		State:      naokifile.EvaluationStateReady,
	})
	snap = runPromotability(t, promotabilitySubject(withSmoke, validDoc(true)))
	if !snap.Promotable {
		t.Fatalf("BUILD+SMOKE READY must enable Publish; blocked by %q", snap.PromotionBlockedReason)
	}
}

func TestExecute_evaluationForOtherRevisionDoesNotUnlock(t *testing.T) {
	snap := runPromotability(t, promotabilitySubject(
		[]naokifile.Evaluation{{
			RevisionID: "rev-OTHER",
			Operation:  naokifile.OperationBuild,
			State:      naokifile.EvaluationStateReady,
		}},
		validDoc(false),
	))

	if snap.Promotable {
		t.Fatal("a BUILD for a different revision must not enable Publish")
	}
}

func TestExecute_notPromotableWithoutDraft(t *testing.T) {
	uc := get.NewUseCase(
		&stubDrafts{}, &stubLinks{}, &stubRepos{}, &stubInstallations{}, nil,
		&stubEvaluations{}, &stubParser{parsed: validDoc(false)},
	)

	snap := runPromotability(t, uc)
	if snap.Promotable || snap.PromotionBlockedReason != "Save a draft before publishing." {
		t.Fatalf("promotable=%v reason=%q", snap.Promotable, snap.PromotionBlockedReason)
	}
}
