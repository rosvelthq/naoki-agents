// Package enqueue owns the "ticket transition → evaluation job" seam.
//
// It is invoked from [tickets/transition/use_case.go] after a successful
// transition to [ticket.StatusTodo], inside the same transaction. The
// use case validates the "workable for Naoki" rule (plan 02 principles)
// before producing the payload the evaluation worker consumes.
//
// On a non-workable ticket it returns (Response{Enqueued: false}, nil)
// — absence of a job is never an error, it is the ordinary outcome for
// human-owned tickets or projects without repo links. Errors are reserved
// for infrastructure failures (repo lookup, provider token mint, queue
// insert).
package enqueue
