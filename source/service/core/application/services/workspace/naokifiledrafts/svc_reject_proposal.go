package naokifiledrafts

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) RejectProposal(ctx context.Context, request interfaces.NaokifileProposalDecisionRequest) (naokifile.Revision, error) {
	revision, err := s.proposal(ctx, request)
	if err != nil {
		return naokifile.Revision{}, err
	}
	if revision.ProposalState != naokifile.ProposalStateProposed {
		return naokifile.Revision{}, ErrInvalidRequest
	}
	if err := revision.DecideProposal(naokifile.ProposalStateRejected, request.AccountID, time.Now().UTC()); err != nil {
		return naokifile.Revision{}, fmt.Errorf("reject proposal: %w", err)
	}
	decided, err := s.revisions.Decide(ctx, *revision, naokifile.ProposalStateProposed)
	if err != nil {
		return naokifile.Revision{}, fmt.Errorf("persist rejected proposal: %w", err)
	}
	return *decided, nil
}
