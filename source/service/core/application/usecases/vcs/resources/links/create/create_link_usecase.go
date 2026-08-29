package create

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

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
	identities    output.VCSUserIdentityRepository
	client        output.VCSUserOAuthClient
	installations output.VCSInstallationRepository
	projects      output.ProjectRepository
	repos         output.VCSRepositoryRepository
	links         output.VCSRepositoryLinkRepository
	txMgr         output.TxManager
	jobDispatch   interfaces.JobDispatchService
	broadcast     interfaces.BroadcastService
	entitlements  interfaces.EntitlementsService
	naokifiles    output.NaokifileRepository
}

func NewUseCase(
	identities output.VCSUserIdentityRepository,
	client output.VCSUserOAuthClient,
	installations output.VCSInstallationRepository,
	projects output.ProjectRepository,
	repos output.VCSRepositoryRepository,
	links output.VCSRepositoryLinkRepository,
	txMgr output.TxManager,
	jobDispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
	entitlements interfaces.EntitlementsService,
	naokifiles output.NaokifileRepository,
) *UseCase {
	if entitlements == nil {
		panic("create: entitlements service is required")
	}
	if naokifiles == nil {
		panic("create: naokifile repository is required")
	}
	return &UseCase{
		identities:    identities,
		client:        client,
		installations: installations,
		projects:      projects,
		repos:         repos,
		links:         links,
		txMgr:         txMgr,
		jobDispatch:   jobDispatch,
		broadcast:     broadcast,
		entitlements:  entitlements,
		naokifiles:    naokifiles,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// Execute implements plan 07 step 5 end-to-end. Order matters: project
// ownership and installation existence are cheap local checks, so run them
// before hitting GitHub. The live per-request GitHub call is what proves the
// user can actually see the repo — do not short-circuit based on a prior link.
