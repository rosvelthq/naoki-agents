package listinstallationrepositories

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

var ErrNoIdentity = errors.New("user has no linked GitHub identity")

type UseCase struct {
	identities output.VCSUserIdentityRepository
	client     output.VCSUserOAuthClient
}

func NewUseCase(identities output.VCSUserIdentityRepository, client output.VCSUserOAuthClient) *UseCase {
	return &UseCase{identities: identities, client: client}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" {
		return Response{}, errors.New("user id is required")
	}
	if cmd.ExternalInstallationID == "" {
		return Response{}, errors.New("installation id is required")
	}
	ident, err := u.identities.GetByAccount(ctx, cmd.UserID, vcs.ProviderGitHub)
	if err != nil {
		return Response{}, fmt.Errorf("load identity: %w", err)
	}
	if ident == nil {
		return Response{}, ErrNoIdentity
	}

	repos, err := u.client.ListInstallationRepositories(ctx, ident.AccessToken, cmd.ExternalInstallationID)
	if err != nil {
		return Response{}, fmt.Errorf("list installation repositories: %w", err)
	}
	out := make([]Repository, 0, len(repos))
	for _, r := range repos {
		out = append(out, Repository{
			RepoID:   r.RepoID,
			FullName: r.FullName,
			Private:  r.Private,
			Admin:    r.Admin,
		})
	}
	return Response{Repositories: out}, nil
}
