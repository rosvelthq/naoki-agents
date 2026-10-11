package accept

import "context"

func (u *UseCase) Execute(ctx context.Context, c Command) (Response, error) {
	s, e := u.drafts.AcceptProposal(ctx, c.NaokifileProposalDecisionRequest)
	if e != nil {
		return Response{}, e
	}
	return Response{Snapshot: s}, nil
}
