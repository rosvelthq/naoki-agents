// Package process is the EXECUTION worker's pre-loop step: it loads
// ticket / repo / project context, runs pre-flight gates, clones the
// repo, starts a writable container, runs SETUP, hands control to the
// injected agentic [Loop], captures the resulting diff, and returns a
// [Result] for the apply / publish steps to persist and surface.
//
// The loop itself is injected behind a one-method interface so this
// package has no LLM dependency — that lets the loop be tested
// independently (Phase EE) and lets ED be tested with a fake [Loop]
// that returns canned [LoopResult]s.
//
// Spec: .context/plan/IP-184/22-flow-workers/08-execution-process.md
package process
