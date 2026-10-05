package jobmachine

import "errors"

var (
	// ErrNoJob is returned by [Queue.Claim] and [Queue.ClaimCapped] when the
	// queue has no claimable rows. Workers treat it as "sleep and retry", not
	// a failure.
	ErrNoJob = errors.New("jobmachine: no claimable job")

	// ErrLeaseLost is returned by the writes that close a claim when the row
	// is no longer held by that claim: a later claim took it, or it was
	// cancelled or reclaimed. Nothing was written. Workers log it; it is not
	// a job failure.
	ErrLeaseLost = errors.New("jobmachine: lease lost")
)
