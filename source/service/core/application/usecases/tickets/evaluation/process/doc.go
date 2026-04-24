// Package process runs an EVALUATION job end-to-end, on the host.
//
// For each repository linked to the ticket's project, the use case:
//
//  1. Clones the repository on the host via [output.GitWorkspace] using a
//     short-lived installation token from [output.VCSProvider]. The token
//     never crosses into the container namespace.
//  2. Creates one container per repository via [output.ContainerRuntime]
//     with the cloned tree bind-mounted ReadOnly at /workspace.
//  3. Runs a small exploration script inside the container and collects
//     the buffered stdout on the host.
//  4. Calls [output.LLMClient] on the host with the collected exploration
//     output to produce a short summary and proposed plan.
//  5. Cleans up the container and host workspace directory unconditionally.
//
// The use case returns a structured [Result]; it does not mutate ticket
// state or post comments — plan 04 owns those side-effects.
//
// Errors per repository are captured in the per-repo [RepoSummary.Error]
// rather than aborting the whole job: one broken repo should not nuke an
// otherwise successful evaluation. The caller (the worker in
// presentation/.../workers/evaluation) inspects the overall error only for
// infrastructure-class failures.
package process
