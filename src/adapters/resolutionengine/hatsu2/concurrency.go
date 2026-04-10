package hatsu2

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// executeBatch dispatches tool calls concurrently when all are read-only,
// otherwise serially.
func (e *Engine) executeBatch(
	ctx context.Context,
	calls []ports.LLMToolCall,
	allTools []tool.Tool,
	provider output.ToolProvider,
	failures map[failureKey]int,
) []toolExecResult {
	if len(calls) == 0 {
		return nil
	}
	if len(calls) == 1 || !allReadOnly(calls, allTools) {
		return e.executeSerial(ctx, calls, provider, failures)
	}
	return e.executeConcurrent(ctx, calls, provider, failures)
}

// executeSerial runs tool calls one at a time.
func (e *Engine) executeSerial(
	ctx context.Context,
	calls []ports.LLMToolCall,
	provider output.ToolProvider,
	failures map[failureKey]int,
) []toolExecResult {
	results := make([]toolExecResult, len(calls))
	for i, tc := range calls {
		results[i] = e.executeSingleTool(ctx, provider, tc, failures)
	}
	return results
}

// executeConcurrent fans out read-only tool calls behind a semaphore.
// Results are written to a pre-allocated slice so order is preserved.
func (e *Engine) executeConcurrent(
	ctx context.Context,
	calls []ports.LLMToolCall,
	provider output.ToolProvider,
	failures map[failureKey]int,
) []toolExecResult {
	sem := make(chan struct{}, e.config.MaxConcurrentTools)
	results := make([]toolExecResult, len(calls))
	var wg sync.WaitGroup

	// Give each goroutine its own snapshot of the failures map to avoid
	// concurrent map writes. After all goroutines complete, merge the
	// snapshots back so failure counts persist across loop iterations.
	localFails := make([]map[failureKey]int, len(calls))
	for i, tc := range calls {
		lf := make(map[failureKey]int, len(failures))
		for k, v := range failures {
			lf[k] = v
		}
		localFails[i] = lf

		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, c ports.LLMToolCall, f map[failureKey]int) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = e.executeSingleTool(ctx, provider, c, f)
		}(i, tc, lf)
	}
	wg.Wait()

	// Merge failure counts back: take the max for each key so that
	// concurrent increments are not lost across iterations.
	for _, lf := range localFails {
		for k, v := range lf {
			if v > failures[k] {
				failures[k] = v
			}
		}
	}
	return results
}

func (e *Engine) executeSingleTool(
	ctx context.Context,
	provider output.ToolProvider,
	tc ports.LLMToolCall,
	failures map[failureKey]int,
) toolExecResult {
	toolCtx := ctx
	if e.config.ToolTimeout > 0 {
		var cancel context.CancelFunc
		toolCtx, cancel = context.WithTimeout(ctx, e.config.ToolTimeout)
		defer cancel()
	}

	result, err := provider.Execute(toolCtx, tc.Name, tc.Arguments)

	key := failureKey{name: tc.Name, args: string(tc.Arguments)}

	if err != nil || !result.Success {
		failures[key]++
		errMsg := result.Error
		if err != nil {
			errMsg = err.Error()
		}
		errMsg = tool.TruncateError(errMsg)

		if failures[key] >= e.config.MaxToolRetries {
			return toolExecResult{
				callID:  tc.ID,
				content: fmt.Sprintf("Error: %s (max retries exceeded)", errMsg),
				abort:   true,
			}
		}
		return toolExecResult{
			callID:  tc.ID,
			content: fmt.Sprintf("Error: %s", errMsg),
		}
	}

	delete(failures, key)
	return toolExecResult{
		callID:  tc.ID,
		content: tool.TruncateOutput(result.Output, tool.MaxToolOutputLen),
	}
}

// allReadOnly returns true when every tool call targets a read-only tool.
func allReadOnly(calls []ports.LLMToolCall, tools []tool.Tool) bool {
	idx := make(map[string]bool, len(tools))
	for _, t := range tools {
		idx[t.Name] = t.ReadOnly
	}
	for _, c := range calls {
		if ro, ok := idx[c.Name]; !ok || !ro {
			return false
		}
	}
	return true
}
