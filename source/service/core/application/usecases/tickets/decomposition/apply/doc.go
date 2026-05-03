// Package apply persists the structured outcome of a DECOMPOSITION job
// onto the ticket aggregate and enqueues one EVALUATION job per child.
//
// It is the seam between "the agent split the ticket into N pieces" and
// "the system reflects the split". It writes:
//
//   - one row per child in `tickets` (inheriting tracker_id,
//     assigned_agent_id, priority from the parent; status=TODO);
//   - N CHILD_OF edges in `ticket_relations` linking each child to the
//     parent (atomic via TicketRepository.LinkChildren);
//   - one append-only row in `ticket_decompositions` (audit + summary,
//     referenced by source_ref = job.ID);
//   - tickets.status on the parent → BLOCKED on success (parent waits
//     for the children to land);
//   - one follow-up EVALUATION job per child (idem
//     "ticket:<childID>:evaluation", lock "project:<id>") so each child
//     re-enters the flow and may itself decompose, execute, or block.
//
// All five writes belong in one transaction; the worker's onResult
// callback owns that. The use case is repo-agnostic about transactions.
//
// Spec: .context/plan/IP-184/22-flow-workers/03-decomposition-apply.md
package apply
