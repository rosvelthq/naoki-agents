package listbranches

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" || cmd.LinkID == "" {
		return Response{}, errors.New("user id and link id are required")
	}

	link, err := u.links.GetByID(ctx, cmd.LinkID)
	if err != nil {
		return Response{}, fmt.Errorf("get link: %w", err)
	}
	if link == nil {
		return Response{}, ErrLinkNotFound
	}

	repo, err := u.repos.GetByID(ctx, link.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return Response{}, fmt.Errorf("repository %s not found for link %s", link.RepositoryID, cmd.LinkID)
	}

	ident, err := u.identities.GetByAccount(ctx, cmd.UserID, vcs.ProviderGitHub)
	if err != nil {
		return Response{}, fmt.Errorf("load identity: %w", err)
	}
	if ident == nil {
		return Response{}, ErrNoIdentity
	}

	parts := strings.SplitN(repo.FullName, "/", 2)
	if len(parts) != 2 {
		return Response{}, fmt.Errorf("invalid repository full_name %q", repo.FullName)
	}

	branches, err := u.client.ListBranches(ctx, ident.AccessToken, parts[0], parts[1])
	if err != nil {
		return Response{}, fmt.Errorf("list branches: %w", err)
	}
	return Response{Branches: branches}, nil
}
