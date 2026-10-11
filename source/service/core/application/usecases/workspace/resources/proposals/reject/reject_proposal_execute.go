package reject

import "context"

func (u *UseCase) Execute(ctx context.Context, c Command) (Response, error) {
	x, e := u.drafts.RejectProposal(ctx, c.NaokifileProposalDecisionRequest)
	if e != nil {
		return Response{}, e
	}
	return Response{Revision: x}, nil
}
