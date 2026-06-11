package dependencyanalyzer

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/ticketeventappend/dependencyhint"
	"naokiagents/service/core/domain/ticketevent"
)

type dependencyHintAppendRequest struct {
	TicketID string
	JobID    string
	Payload  dependencyhint.Payload
}

func (dependencyHintAppendRequest) Kind() ticketevent.Kind { return ticketevent.KindDependencyHint }

func (r dependencyHintAppendRequest) RequestTicketID() string { return r.TicketID }

func (r dependencyHintAppendRequest) RequestJobID() string { return r.JobID }

func (r dependencyHintAppendRequest) RequestStatus() ticketevent.Status { return ticketevent.StatusInfo }

func (r dependencyHintAppendRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(r.Payload)
}

var _ interfaces.TicketEventAppendRequest = dependencyHintAppendRequest{}

func (s *service) ApplySuggestions(ctx context.Context, _, ticketID, jobID string, blockers []DetectedBlocker) error {
	if s.deps.EventAppend == nil || len(blockers) == 0 {
		return nil
	}
	reqs := make([]interfaces.TicketEventAppendRequest, 0, len(blockers))
	for _, b := range blockers {
		if ClassifyConfidence(b.Confidence) != ActionSuggest {
			continue
		}
		reqs = append(reqs, dependencyHintAppendRequest{
			TicketID: ticketID,
			JobID:    jobID,
			Payload: dependencyhint.BuildPayload(
				b.BlockerTicketID, string(b.Kind), b.Reason, b.Confidence,
			),
		})
	}
	if len(reqs) == 0 {
		return nil
	}
	if _, err := s.deps.EventAppend.Append(ctx, reqs...); err != nil {
		return fmt.Errorf("append dependency hints: %w", err)
	}
	return nil
}
