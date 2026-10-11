package listforinstallation

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" {
		return Response{}, errors.New("user id is required")
	}
	if cmd.ExternalInstallationID == "" {
		return Response{}, errors.New("installation id is required")
	}
	token, err := u.tokens.AccessToken(ctx, cmd.UserID)
	if err != nil {
		return Response{}, err
	}

	repos, err := u.client.ListInstallationRepositories(ctx, token, cmd.ExternalInstallationID)
	if errors.Is(err, output.ErrVCSUserTokenRejected) {
		return Response{}, ErrNoIdentity
	}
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
