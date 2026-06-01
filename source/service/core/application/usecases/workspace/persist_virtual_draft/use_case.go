package persist_virtual_draft

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase persists canonical NAOKIFILE bytes into virtual_naokifiles.
type UseCase struct {
	virtuals output.NaokifileRepository
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// New requires a non-nil virtuals repository pointer.
func New(virtuals output.NaokifileRepository) *UseCase {
	return &UseCase{virtuals: virtuals}
}

// Execute upserts [Command.CanonicalYAML] for [Command.RepoID].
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
