// Package publish moves the apply-side state of a completed EXECUTION
// attempt out into the world: opens the pull request and posts a
// matching tracker comment. The branch itself is already on origin —
// the process step pushes it before tearing the environment down so the
// credential-bearing remote URL stays inside the sandbox.
//
// Idempotency: the per-attempt marker `<!-- naoki-execution:<attemptID> -->`
// is embedded in both the PR body and the tracker comment. A second
// publish call sees the attempt's PRNumber already set and updates the
// existing PR body in place; the tracker step searches the SYSTEM
// thread for the marker and skips when present.
//
// Non-success attempts (GaveUp / Failed / Aborted) skip the PR step but
// still post a tracker comment — the audit signal is the whole point of
// running publish in those branches.
package publish
