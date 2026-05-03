package hatsu

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/service/core/application/usecases/tickets/execution/tools"
	"naokiagents/service/core/ports/output"
)

// readOnlyTools is the set the loop is willing to run concurrently in a
// single batch. Mutating tools (write_file, apply_patch, run, plus the
// virtual done/give_up) execute serially. Conservative — it's safe to
// add tools here as we observe live traffic.
var readOnlyTools = map[string]bool{
	"read_file":  true,
	"list_dir":   true,
	"grep":       true,
	"git_status": true,
	"git_diff":   true,
}

// toolExecResult is a single dispatcher outcome bundled with the
// originating call ID for the tool-result message.
type toolExecResult struct {
	callID  string
	content string
	abort   bool
	stop    output.LLMMessageRole // unused; kept for parity with the loop's other state
}

// failureKey tracks consecutive failures per (name, args) tuple.
type failureKey struct{ name, args string }

// executeBatch dispatches calls. Read-only-only batches fan out;
// otherwise serial.
func (e *Engine) executeBatch(
	ctx context.Context,
	calls []output.LLMToolCall,
	disp *tools.Dispatcher,
	failures map[failureKey]int,
) []toolExecResult {
	if len(calls) == 0 {
		return nil
	}
	if len(calls) == 1 || !allReadOnly(calls) {
		return e.executeSerial(ctx, calls, disp, failures)
	}
	return e.executeConcurrent(ctx, calls, disp, failures)
}

func (e *Engine) executeSerial(
	ctx context.Context,
	calls []output.LLMToolCall,
	disp *tools.Dispatcher,
	failures map[failureKey]int,
) []toolExecResult {
	out := make([]toolExecResult, len(calls))
	for i, tc := range calls {
		out[i] = e.executeOne(ctx, tc, disp, failures)
	}
	return out
}

func (e *Engine) executeConcurrent(
	ctx context.Context,
	calls []output.LLMToolCall,
	disp *tools.Dispatcher,
	failures map[failureKey]int,
) []toolExecResult {
	const sem = 8
	gate := make(chan struct{}, sem)
	out := make([]toolExecResult, len(calls))
	var wg sync.WaitGroup

	// Snapshot the failures map per goroutine to dodge races; reconcile
	// (max wins) after Wait so counts persist across iterations.
	locals := make([]map[failureKey]int, len(calls))
	for i, tc := range calls {
		lf := make(map[failureKey]int, len(failures))
		for k, v := range failures {
			lf[k] = v
		}
		locals[i] = lf
		wg.Add(1)
		gate <- struct{}{}
		go func(idx int, c output.LLMToolCall, f map[failureKey]int) {
			defer wg.Done()
			defer func() { <-gate }()
			out[idx] = e.executeOne(ctx, c, disp, f)
		}(i, tc, lf)
	}
	wg.Wait()
	for _, lf := range locals {
		for k, v := range lf {
			if v > failures[k] {
				failures[k] = v
			}
		}
	}
	return out
}

// executeOne dispatches a single call. The dispatcher distinguishes
// model-recoverable errors (returned as Result.Content with no Go err)
// from infra errors (Go err). Repeated infra errors for the same
// (name, args) tuple flip the abort flag so the loop can stop with
// StoppedReasonToolError.
func (e *Engine) executeOne(
	ctx context.Context,
	tc output.LLMToolCall,
	disp *tools.Dispatcher,
	failures map[failureKey]int,
) toolExecResult {
	res, err := disp.Dispatch(ctx, tc)
	key := failureKey{name: tc.Name, args: string(tc.Arguments)}
	if err != nil {
		failures[key]++
		msg := fmt.Sprintf("tool error: %v", err)
		if failures[key] >= e.cfg.MaxToolFailures {
			return toolExecResult{callID: tc.ID, content: msg + " (max retries exceeded)", abort: true}
		}
		return toolExecResult{callID: tc.ID, content: msg}
	}
	delete(failures, key)
	return toolExecResult{
		callID:  tc.ID,
		content: res.Content,
		abort:   res.Abort,
	}
}

// allReadOnly reports whether every call in calls is in readOnlyTools.
func allReadOnly(calls []output.LLMToolCall) bool {
	for _, c := range calls {
		if !readOnlyTools[c.Name] {
			return false
		}
	}
	return true
}
