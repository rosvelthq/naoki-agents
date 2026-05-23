// Package process is the DECOMPOSITION use case: one LLM call that turns
// a COMPLEX ticket into a structured plan of N child tickets.
//
// Unlike EVALUATION, this step has no environment, no workspace clone, no
// inventory. It is purely a single-turn prompt → JSON → validated
// []ChildTicket. The persistence + child-ticket creation happens in the
// sibling apply package.
//
// Spec: .context/plan/IP-184/22-flow-workers/02-decomposition-process.md
package process
