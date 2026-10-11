package cancelevaluation

import "context"

func (u *UseCase) Execute(ctx context.Context, c Command) (Response, error) {
	o, e := u.pipeline.Cancel(ctx, c.NaokifileOperationRequest)
	if e != nil {
		return Response{}, e
	}
	return Response{Outcome: o}, nil
}
