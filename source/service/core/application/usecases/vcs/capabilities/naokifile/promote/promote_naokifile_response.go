package promote

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Promotion *output.NaokifilePromotion
	// ReviewTrackerID is set only when this call created the review ticket, so
	// callers can deep-link it. Empty when the ticket already existed.
	ReviewTrackerID string
	// ReviewTicketError explains why no review ticket accompanies an otherwise
	// successful promotion. Empty on success and when the feature is unwired.
	// It is not an error return: the pull request is open either way.
	ReviewTicketError string
}
