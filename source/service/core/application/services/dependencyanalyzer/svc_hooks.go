package dependencyanalyzer

import (
	"context"
	"fmt"
)

func (s *service) BeforeMoveToInProgress(ctx context.Context, orgID, ticketID string) error {
	top, err := s.runAutoBlock(ctx, orgID, ticketID, "")
	if err != nil {
		return err
	}
	if top != nil {
		return fmt.Errorf("%w: blocked by ticket %s (%s)", ErrDependencyConflict, top.BlockerTicketID, top.Reason)
	}
	return nil
}

func (s *service) PreflightCheck(ctx context.Context, orgID, ticketID, jobID string) (*DetectedBlocker, error) {
	return s.runAutoBlock(ctx, orgID, ticketID, jobID)
}

func (s *service) PostPublishCheck(ctx context.Context, orgID, ticketID, jobID string, shippedPaths []string) (*DetectedBlocker, error) {
	if len(shippedPaths) == 0 {
		return nil, nil
	}
	blocker, err := s.detectShippedPathBlocker(ctx, ticketID, shippedPaths)
	if err != nil || blocker == nil {
		return nil, err
	}
	if err := s.ApplyBlocker(ctx, orgID, ticketID, *blocker); err != nil {
		return nil, err
	}
	_ = jobID
	return blocker, nil
}

// WireOnStart analyzes project peers and persists high-confidence BLOCKED_BY
// edges (moving the dependent to BLOCKED with agentic=DEPENDENCY when the
// blocker is still open) plus suggest-band dependency hints. Runs at evaluation
// job start before the agent loop.
func (s *service) WireOnStart(ctx context.Context, orgID, ticketID, jobID string) error {
	result, err := s.AnalyzeDependencies(ctx, ticketID)
	if err != nil {
		return err
	}
	top := topAutoBlocker(result.Blockers)
	if top != nil {
		if err := s.ApplyBlocker(ctx, orgID, ticketID, *top); err != nil {
			return err
		}
	}
	return s.ApplySuggestions(ctx, orgID, ticketID, jobID, suggestBlockers(result.Blockers))
}

func (s *service) runAutoBlock(ctx context.Context, orgID, ticketID, jobID string) (*DetectedBlocker, error) {
	result, err := s.AnalyzeDependencies(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	top := topAutoBlocker(result.Blockers)
	if top == nil {
		if err := s.ApplySuggestions(ctx, orgID, ticketID, jobID, suggestBlockers(result.Blockers)); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err := s.ApplyBlocker(ctx, orgID, ticketID, *top); err != nil {
		return nil, err
	}
	return top, nil
}
