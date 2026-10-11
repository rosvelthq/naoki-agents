package promote

import (
	"context"
	"fmt"
	"strings"

	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// ReviewTicketCreator opens the ticket that wraps a promoted pull request.
// Narrow on purpose: promote needs exactly one operation from the tickets side,
// and reusing the create usecase keeps thread cardinality (D-THR-10) and the
// tracker broadcast in one place instead of re-implementing them here.
type ReviewTicketCreator interface {
	Execute(ctx context.Context, cmd createticket.Command) (createticket.Response, error)
}

// reviewTicketOutcome is what the ticket step adds to a promotion.
//
// TrackerID is what the UI needs to deep-link the ticket, so it is resolved on
// every call — not only the one that creates it. Returning it just once left a
// second Publish reporting a ticket the user could not open.
type reviewTicketOutcome struct {
	Promotion *output.NaokifilePromotion
	TrackerID string
	Problem   string
}

// ensureReviewTicket links an IN_REVIEW ticket to a promotion whose PR is open.
//
// It is idempotent through promotion.ReviewTicketID: an already-linked promotion
// is returned untouched, and a promotion that lost its ticket to a mid-flight
// failure gets one on the next Publish. That is the whole reason the column
// exists — promote itself returns early once the PR is open, so without a
// durable link a failed ticket creation could never be retried.
//
// Failures are soft: the pull request is the artifact that matters and it is
// already open, so a tickets-side problem is reported, not raised.
func (u *UseCase) ensureReviewTicket(
	ctx context.Context,
	cmd Command,
	promotion *output.NaokifilePromotion,
) reviewTicketOutcome {
	if promotion == nil {
		return reviewTicketOutcome{Promotion: promotion}
	}
	if u.reviewTickets == nil || u.trackers == nil {
		return reviewTicketOutcome{Promotion: promotion}
	}
	if promotion.PullRequestURL == "" {
		return reviewTicketOutcome{Promotion: promotion}
	}

	trackers, _, err := u.trackers.ListByProject(ctx, cmd.ProjectID, 0, 1)
	if err != nil {
		return reviewTicketOutcome{Promotion: promotion, Problem: fmt.Sprintf("list ticket trackers: %v", err)}
	}
	if len(trackers) == 0 {
		return reviewTicketOutcome{
			Promotion: promotion,
			Problem:   "project has no ticket tracker to file the review ticket in",
		}
	}
	trackerID := trackers[0].ID

	// Already linked: hand back the tracker so the UI can still open the ticket.
	if promotion.ReviewTicketID != "" {
		return reviewTicketOutcome{Promotion: promotion, TrackerID: trackerID}
	}

	status := string(ticket.StatusInReview)
	created, err := u.reviewTickets.Execute(ctx, createticket.Command{
		AccountID:   cmd.RequestedByAccountID,
		TrackerID:   trackerID,
		Name:        reviewTicketName(promotion),
		Description: reviewTicketDescription(promotion),
		Status:      &status,
	})
	if err != nil {
		return reviewTicketOutcome{Promotion: promotion, Problem: fmt.Sprintf("create review ticket: %v", err)}
	}
	if created.ID == "" {
		return reviewTicketOutcome{Promotion: promotion, Problem: "create review ticket: no ticket id returned"}
	}

	linked := *promotion
	linked.ReviewTicketID = created.ID
	stored, err := u.promotions.Upsert(ctx, linked)
	if err != nil {
		// The ticket exists but the link did not persist. Report it: a retry
		// would otherwise open a second ticket for the same pull request.
		return reviewTicketOutcome{
			Promotion: promotion,
			TrackerID: trackerID,
			Problem:   fmt.Sprintf("link review ticket %s to promotion: %v", created.ID, err),
		}
	}
	return reviewTicketOutcome{Promotion: stored, TrackerID: trackerID}
}

func reviewTicketName(promotion *output.NaokifilePromotion) string {
	if promotion.PullRequestNumber != nil {
		return fmt.Sprintf("[naoki] NAOKIFILE #%d", *promotion.PullRequestNumber)
	}
	return "[naoki] NAOKIFILE promotion"
}

func reviewTicketDescription(promotion *output.NaokifilePromotion) string {
	var b strings.Builder
	b.WriteString("Review the NAOKIFILE promoted from the Lab.\n\n")
	b.WriteString("Pull request: " + promotion.PullRequestURL + "\n")
	b.WriteString("Branch: `" + promotion.HeadBranch + "` → `" + promotion.BaseBranch + "`\n")
	b.WriteString("Revision: `" + promotion.RevisionID + "`\n")
	b.WriteString("Document hash: `" + promotion.DocumentHash + "`\n")
	return b.String()
}
