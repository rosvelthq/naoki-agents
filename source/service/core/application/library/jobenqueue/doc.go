// Package jobenqueue holds shared enqueue configuration and per-kind enqueue
// request types (one subpackage per job kind). Workers decode via each
// pipeline's library/payload or domain/job (L-JOB-04).
//
// # Subpackage naming
//
// Each kind lives under library/jobenqueue/<name>/ where <name> equals
// [job.Kind.EnqueuePackageName] (lower case, underscores removed):
//
//   - TICKETS_EVALUATION → ticketsevaluation
//   - TICKETS_EXECUTION → ticketsexecution
//   - DECOMPOSITION → decomposition
//   - CODE_REVIEW → codereview
//   - NAOKIFILE_EVALUATION → naokifileevaluation
//   - REPOSITORY_INITIALIZATION → repositoryinitialization
//   - SEND_EMAIL → sendemail
//   - OUTBOUND_CHECK → outboundcheck
//   - GIT_SYNC_BASE → gitsyncbase
//   - TICKET_ACTION_RUN → ticketactionrun
//
// New kinds: add a subfolder matching EnqueuePackageName, not by extending
// [interfaces.JobDispatchService].
//
// # Payload contract
//
// Encode: jobenqueue/<kind>/JobPayload and JobRequest.PayloadBytes.
// Decode owner per kind (keep JSON fields in sync):
//
//   - TICKETS_EVALUATION → usecases/tickets/capabilities/ticketsevaluation/library/payload
//   - TICKETS_EXECUTION → usecases/tickets/capabilities/ticketsexecution/library/payload
//   - DECOMPOSITION → usecases/tickets/capabilities/decomposition/library/payload
//   - CODE_REVIEW → usecases/tickets/capabilities/codereview/library/payload
//   - NAOKIFILE_EVALUATION → usecases/workspace/capabilities/naokifile/evaluation/library/payload
//   - REPOSITORY_INITIALIZATION → usecases/vcs/capabilities/repositoryinitialization/library/payload
//   - SEND_EMAIL → domain/job (UnmarshalEmailPayload)
//   - OUTBOUND_CHECK → domain/job (UnmarshalOutboundCheckPayload)
//   - GIT_SYNC_BASE → jobenqueue/gitsyncbase.Unmarshal (+ domain/job.UnmarshalGitSyncBasePayload)
//   - TICKET_ACTION_RUN → jobenqueue/ticketactionrun.Unmarshal
//
// When changing JSON fields, update encode, decode, and the kind's
// TestJobRequest_DecodeContract (required when a decode owner exists).
//
// # Dispatch batch semantics
//
// [interfaces.JobDispatchService.Enqueue] persists variadic requests
// sequentially; a failure on request N leaves 1..N-1 already queued with
// no rollback. Multi-job callers must tolerate partial enqueue or compensate.
package jobenqueue
