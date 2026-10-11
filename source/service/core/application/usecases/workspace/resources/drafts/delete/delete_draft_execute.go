package delete

import (
	"context"
)

func (u *UseCase) Execute(ctx context.Context, c Command) (Response, error) {
	s, e := u.drafts.Discard(ctx, c.NaokifileDiscardDraftRequest)
	if e != nil {
		return Response{}, e
	}
	return Response{Snapshot: s}, nil
}
