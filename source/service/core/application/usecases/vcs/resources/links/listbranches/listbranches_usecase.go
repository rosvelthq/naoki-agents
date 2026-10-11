package listbranches

import (
	"errors"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var (
	ErrLinkNotFound = errors.New("repository link not found")
	ErrNoIdentity   = interfaces.ErrVCSUserNotConnected
)

type UseCase struct {
	links  output.VCSRepositoryLinkRepository
	repos  output.VCSRepositoryRepository
	tokens interfaces.VCSUserTokenService
	client output.VCSUserOAuthClient
}

func NewUseCase(
	links output.VCSRepositoryLinkRepository,
	repos output.VCSRepositoryRepository,
	tokens interfaces.VCSUserTokenService,
	client output.VCSUserOAuthClient,
) *UseCase {
	return &UseCase{links: links, repos: repos, tokens: tokens, client: client}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
