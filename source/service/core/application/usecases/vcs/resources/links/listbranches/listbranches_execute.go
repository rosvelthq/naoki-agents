package listbranches

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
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

	token, err := u.tokens.AccessToken(ctx, cmd.UserID)
	if err != nil {
		return Response{}, err
	}

	parts := strings.SplitN(repo.FullName, "/", 2)
	if len(parts) != 2 {
		return Response{}, fmt.Errorf("invalid repository full_name %q", repo.FullName)
	}

	branches, err := u.client.ListBranches(ctx, token, parts[0], parts[1])
	if errors.Is(err, output.ErrVCSUserTokenRejected) {
		return Response{}, ErrNoIdentity
	}
	if err != nil {
		return Response{}, fmt.Errorf("list branches: %w", err)
	}
	return Response{Branches: branches}, nil
}
