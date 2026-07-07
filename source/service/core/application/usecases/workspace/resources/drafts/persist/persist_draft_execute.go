package persist

import (
	"context"
	"errors"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u == nil || u.virtuals == nil {
		return Response{}, errors.New("persist_virtual_draft: nil repository")
	}
	if cmd.RepoID == "" {
		return Response{}, errors.New("persist_virtual_draft: repo id is required")
	}
	if len(cmd.CanonicalYAML) == 0 {
		return Response{}, errors.New("persist_virtual_draft: canonical yaml is required")
	}
	if _, err := u.virtuals.Upsert(ctx, cmd.RepoID, cmd.CanonicalYAML); err != nil {
		return Response{}, fmt.Errorf("persist_virtual_draft: %w", err)
	}
	return Response{}, nil
}
