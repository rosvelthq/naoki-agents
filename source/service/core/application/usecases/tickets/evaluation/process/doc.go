// Package process runs an EVALUATION job end-to-end.
//
// For each repository linked to the ticket's project, the use case:
//
//  1. Creates one container per repository via [output.ContainerRuntime]
//     with an ephemeral workspace volume at /workspace (no host bind mount).
//  2. Clones the repository inside the container using git exec with a
//     short-lived installation token from [output.VCSProvider]. The token
//     is passed only as an exec argument and never stored in container
//     config or labels.
//  3. Runs a small exploration script inside the container and collects
//     the buffered stdout on the host.
//  4. Calls [output.LLMClient] on the host with the collected exploration
//     output to produce a short summary and proposed plan.
//  5. Cleans up the container unconditionally; the ephemeral workspace
//     volume is destroyed with the container.
//
// The use case returns a structured [Result]; it does not mutate ticket
// state or post comments — plan 04 owns those side-effects.
//
// Errors per repository abort the whole job (all-or-none semantics).
package process
