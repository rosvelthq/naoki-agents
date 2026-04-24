// Package workers is the driving adapter that drains the job queue and
// runs the periodic container/workspace reaper. It is the single home
// for transport-side concerns of the queue subsystem (polling, claim,
// dispatch, retry classification, sweep cadence) so the application
// layer stays free of them.
//
// Two top-level types live here:
//
//   - [Pool] is a generic worker pool over [output.JobQueue]. N goroutines
//     each call Claim with the union of registered handler kinds and
//     dispatch the resulting [job.Job] to the matching [Handler]. The
//     pool — not the handler — owns the terminal Complete/Fail decision
//     based on the [HandlerResult] and crash-class classification.
//
//   - [Reaper] is the backstop sweep that removes leaked evaluation
//     containers and per-job workspace directories. It is not job-driven,
//     so it does not satisfy the [Handler] contract; it is bundled here
//     because it is part of the same operational surface (the worker host).
//
// Adding a new job kind = constructing a [Handler] (typically via
// [HandlerFunc] capturing the relevant use cases) and calling
// [Pool.Register] in the composition root. No changes here required.
package workers
