package linkrepository

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	enqueueeval "naokiagents/service/core/application/usecases/repos/enqueue_evaluation"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// EnqueueNaokifileEvaluation is the narrow surface this use case
// consumes from the enqueue_evaluation use case — declared locally so
// tests can substitute a fake without building the full queue graph.
type EnqueueNaokifileEvaluation interface {
	Execute(ctx context.Context, cmd enqueueeval.Command) (enqueueeval.Response, error)
}

// Sentinel errors the HTTP layer maps to distinct status codes without
// leaking implementation detail. In particular, ErrRepoNotLinkable covers
// both "repo isn't under this installation" and "user can't see the repo"
// so a curious client can't distinguish them by error shape.
var (
	ErrNoIdentity          = errors.New("user has no linked GitHub identity")
	ErrProjectNotFound     = errors.New("project not found in this organization")
	ErrInstallationUnknown = errors.New("installation not found in catalog")
	ErrRepoNotLinkable     = errors.New("repository is not linkable by this user under this installation")
	ErrPermissionTooLow    = errors.New("user does not have required permission on repository")
	ErrAlreadyLinked       = errors.New("repository is already linked to this project")
)

type UseCase struct {
	identities                 output.VCSUserIdentityRepository
	client                     output.VCSUserOAuthClient
	installations              output.VCSInstallationRepository
	projects                   output.ProjectRepository
	repos                      output.VCSRepositoryRepository
	links                      output.VCSRepositoryLinkRepository
	txMgr                      output.TxManager
	enqueueNaokifileEvaluation EnqueueNaokifileEvaluation
}

func NewUseCase(
	identities output.VCSUserIdentityRepository,
	client output.VCSUserOAuthClient,
	installations output.VCSInstallationRepository,
	projects output.ProjectRepository,
	repos output.VCSRepositoryRepository,
	links output.VCSRepositoryLinkRepository,
	txMgr output.TxManager,
	enqueueNaokifileEvaluation EnqueueNaokifileEvaluation,
) *UseCase {
	return &UseCase{
		identities:                 identities,
		client:                     client,
		installations:              installations,
		projects:                   projects,
		repos:                      repos,
		links:                      links,
		txMgr:                      txMgr,
		enqueueNaokifileEvaluation: enqueueNaokifileEvaluation,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// Execute implements plan 07 step 5 end-to-end. Order matters: project
// ownership and installation existence are cheap local checks, so run them
// before hitting GitHub. The live per-request GitHub call is what proves the
// user can actually see the repo — do not short-circuit based on a prior link.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" || cmd.OrganizationID == "" || cmd.ProjectID == "" {
		return Response{}, errors.New("user, organization and project are required")
	}
	if cmd.ExternalInstallationID == "" || cmd.RepoID == 0 {
		return Response{}, errors.New("installation id and repo id are required")
	}

	proj, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if proj == nil {
		return Response{}, ErrProjectNotFound
	}

	ident, err := u.identities.GetByAccount(ctx, cmd.UserID, vcs.ProviderGitHub)
	if err != nil {
		return Response{}, fmt.Errorf("load identity: %w", err)
	}
	if ident == nil {
		return Response{}, ErrNoIdentity
	}

	inst, err := u.installations.GetByInstallationRID(ctx, vcs.ProviderGitHub, cmd.ExternalInstallationID)
	if err != nil {
		return Response{}, fmt.Errorf("get installation: %w", err)
	}
	// Cache-miss backfill: a local reset (or a missed webhook) can leave the
	// catalog empty while GitHub still has the App installed. The user's OAuth
	// listing is a trusted, authenticated view, so if GitHub confirms the user
	// sees this installation we self-heal the row instead of failing.
	if inst == nil {
		inst, err = u.backfillInstallation(ctx, ident.AccessToken, cmd.ExternalInstallationID)
		if err != nil {
			return Response{}, err
		}
		if inst == nil {
			return Response{}, ErrInstallationUnknown
		}
	}

	// Live re-validation against GitHub using the user's token. This is
	// where "confused deputy" is defeated: the user must personally be able
	// to see this repo *right now* under this installation.
	repos, err := u.client.ListInstallationRepositories(ctx, ident.AccessToken, cmd.ExternalInstallationID)
	if err != nil {
		return Response{}, fmt.Errorf("list installation repositories: %w", err)
	}
	var match *vcs.InstallationRepo
	for i := range repos {
		if repos[i].RepoID == cmd.RepoID {
			match = &repos[i]
			break
		}
	}
	if match == nil {
		return Response{}, ErrRepoNotLinkable
	}
	if cmd.RequireAdmin && !match.Admin {
		return Response{}, ErrPermissionTooLow
	}

	// Open a tx that spans the repo upsert, link create, and the
	// NAOKIFILE_EVALUATION enqueue. The enqueue must be atomic with the
	// link insert: otherwise a link could exist with no job (orphan) or
	// a job could exist for a link that rolled back (wasted work).
	txCtx, tx, err := u.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Upsert the repo identity row first; the link table only stores the FK.
	// Upserting before the existence check is intentional — the FullName
	// snapshot on vcs_repositories should track the provider even when the
	// user re-tries a link that already exists. default_branch is per-link
	// and is written below.
	repo, err := u.repos.Upsert(txCtx, vcs.Repository{
		InstallationID: inst.ID,
		RepositoryRID:  match.RepoID,
		FullName:       match.FullName,
	})
	if err != nil {
		return Response{}, fmt.Errorf("upsert repository: %w", err)
	}

	exists, err := u.links.ExistsByProjectAndRepository(txCtx, cmd.ProjectID, repo.ID)
	if err != nil {
		return Response{}, fmt.Errorf("check existing link: %w", err)
	}
	if exists {
		return Response{}, ErrAlreadyLinked
	}

	id, err := u.links.Create(txCtx, vcs.RepositoryLink{
		ProjectID:       cmd.ProjectID,
		RepositoryID:    repo.ID,
		DefaultBranch:   match.DefaultBranch,
		CreatedByUserID: cmd.UserID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("create link: %w", err)
	}

	if _, err := u.enqueueNaokifileEvaluation.Execute(txCtx, enqueueeval.Command{
		RepositoryID: repo.ID,
	}); err != nil {
		return Response{}, fmt.Errorf("enqueue naokifile evaluation: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	return Response{
		LinkID:         id,
		ProjectID:      cmd.ProjectID,
		OrganizationID: cmd.OrganizationID,
		InstallationID: inst.ID,
		RepoID:         match.RepoID,
		RepoFullName:   match.FullName,
	}, nil
}

// backfillInstallation reconstructs a catalog row from the user's GitHub OAuth
// view. Returns nil (no error) when the user cannot see the installation —
// the caller turns that into ErrInstallationUnknown.
func (u *UseCase) backfillInstallation(ctx context.Context, accessToken, installationRID string) (*vcs.Installation, error) {
	insts, err := u.client.ListUserInstallations(ctx, accessToken)
	if err != nil {
		return nil, fmt.Errorf("list user installations: %w", err)
	}
	var found *vcs.Installation
	for i := range insts {
		if insts[i].InstallationRID == installationRID {
			found = &insts[i]
			break
		}
	}
	if found == nil {
		return nil, nil
	}
	found.Provider = vcs.ProviderGitHub
	if found.Status == "" {
		found.Status = vcs.InstallationStatusActive
	}
	id, err := u.installations.Upsert(ctx, *found)
	if err != nil {
		return nil, fmt.Errorf("upsert installation: %w", err)
	}
	found.ID = id
	return found, nil
}
