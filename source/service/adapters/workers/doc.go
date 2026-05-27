// Package workers is the driving adapter that drains the job queue and
// runs the periodic environment reaper. It is the single home
// for transport-side concerns of the queue subsystem (polling, claim,
// dispatch, retry classification, sweep cadence) so the application
// layer stays free of them.
//
// Two top-level types live here:
//
//   - [Pool] runs over [output.JobQueue]; each registered handler kinds gets
//     its own goroutine group. Dispatch and terminal Complete/Fail are owned
//     by the pool (see core/application/interfaces WorkerHandler and
//     IsWorkerCrashClass).
//
//   - [Reaper] is the backstop sweep that removes leaked evaluation
//     environments and per-job networks. It is not job-driven; it is bundled
//     here as part of the same operational surface (the worker host).
//
// Adding a new job kind: implement interfaces.WorkerHandler, then
// [Pool.Register] from the composition root.
package workers
