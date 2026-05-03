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

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

// New requires a non-nil virtuals repository pointer.
func New(virtuals output.NaokifileRepository) *UseCase {
	return &UseCase{virtuals: virtuals}
}

// Execute upserts [Command.CanonicalYAML] for [Command.RepoID].
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if u == nil || u.virtuals == nil {
		return Result{}, errors.New("persist_virtual_draft: nil repository")
	}
	if cmd.RepoID == "" {
		return Result{}, errors.New("persist_virtual_draft: repo id is required")
	}
	if len(cmd.CanonicalYAML) == 0 {
		return Result{}, errors.New("persist_virtual_draft: canonical yaml is required")
	}
	if _, err := u.virtuals.Upsert(ctx, cmd.RepoID, cmd.CanonicalYAML); err != nil {
		return Result{}, fmt.Errorf("persist_virtual_draft: %w", err)
	}
	return Result{}, nil
}
