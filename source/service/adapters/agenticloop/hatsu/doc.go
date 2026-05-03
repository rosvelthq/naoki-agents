// Package hatsu is the agentic-loop adapter implementing the
// [process.Loop] seam from the EXECUTION worker.
//
// It is a near-direct port of legacy/src/adapters/resolutionengine/hatsu2:
// the same iteration shape, retry classifier, stall detector, and
// concurrency guards — rewritten against the new [output.LLMAgent] port
// (Phase EB), the [tools.Dispatcher] (Phase EC), and the workspace owned
// by the process step (Phase ED). The legacy ContextManager is dropped:
// v1 keeps the conversation as a simple slice. The token budget guard
// uses an explicit Config.MaxTokens (set by bootstrap); zero disables
// the cumulative token cap.
//
// Spec: .context/plan/IP-184/22-flow-workers/09-execution-loop.md
package hatsu
