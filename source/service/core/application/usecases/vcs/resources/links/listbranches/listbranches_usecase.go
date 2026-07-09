package listbranches

import (
	"errors"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var (
	ErrLinkNotFound = errors.New("repository link not found")
	ErrNoIdentity   = errors.New("user has no linked GitHub identity")
)

type UseCase struct {
	links      output.VCSRepositoryLinkRepository
	repos      output.VCSRepositoryRepository
	identities output.VCSUserIdentityRepository
	client     output.VCSUserOAuthClient
}

func NewUseCase(
	links output.VCSRepositoryLinkRepository,
	repos output.VCSRepositoryRepository,
	identities output.VCSUserIdentityRepository,
	client output.VCSUserOAuthClient,
) *UseCase {
	return &UseCase{links: links, repos: repos, identities: identities, client: client}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
