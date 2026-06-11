package apply

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	applib "naokiagents/service/core/application/usecases/tickets/codereview/apply/library"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/ticketevent"
)

type ReviewedAppendRequest struct {
	TicketID string
	Status   ticketevent.Status
	JobID    string
	Review   codereview.Review
}

var _ interfaces.TicketEventAppendRequest = ReviewedAppendRequest{}

func (ReviewedAppendRequest) Kind() ticketevent.Kind { return ticketevent.KindReviewed }

func (r ReviewedAppendRequest) RequestTicketID() string { return r.TicketID }

func (r ReviewedAppendRequest) RequestJobID() string {
	if r.JobID != "" {
		return r.JobID
	}
	return r.Review.JobID
}

func (r ReviewedAppendRequest) RequestStatus() ticketevent.Status {
	if r.Status != "" {
		return r.Status
	}
	return ticketevent.StatusSucceeded
}

func (r ReviewedAppendRequest) PayloadBytes() ([]byte, error) {
	if r.TicketID == "" {
		return nil, fmt.Errorf("reviewed append: ticket id required")
	}
	return json.Marshal(applib.BuildReviewedPayload(r.Review))
}
