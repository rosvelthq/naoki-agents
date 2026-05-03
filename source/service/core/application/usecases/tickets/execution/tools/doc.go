// Package tools defines the tool catalog the EXECUTION agent loop
// exposes to the LLM, plus the dispatcher that routes one
// [output.LLMToolCall] to its implementation. Tool implementations
// drive the running container via [output.ContainerRuntime.Exec]; they
// do not touch the host directly.
//
// All non-virtual tools enforce a [WorkspacePath] prefix, defaulting to
// `/workspace`. The virtual tools (`done`, `give_up`) never reach the
// runtime — they signal the loop to exit with a [ticketexecution.StoppedReason].
//
// Spec: .context/plan/IP-184/22-flow-workers/07-execution-tools.md
package tools
