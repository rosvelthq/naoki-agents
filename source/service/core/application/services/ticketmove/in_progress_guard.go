package ticketmove

import "context"

// InProgressGuard runs dependency analysis before a manual move to IN_PROGRESS.
type InProgressGuard interface {
	BeforeMoveToInProgress(ctx context.Context, orgID, ticketID string) error
}
