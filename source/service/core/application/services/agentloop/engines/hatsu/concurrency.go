package hatsu

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// readOnlyTools may run at the same time within one batch. http_request is not
// here because it also sends POST, PUT, PATCH and DELETE: those must keep the
// order the model asked for.
var readOnlyTools = map[string]bool{
	"read_file":  true,
	"list_dir":   true,
	"grep":       true,
	"git_status": true,
	"git_diff":   true,
	"web_search": true,
	"web_fetch":  true,
}

type toolExecResult struct {
	callID  string
	call    output.LLMToolCall
	content string
	output  agentloop.ToolOutput
	err     error
	abort   bool
	stop    agentloop.StopReason
}

type toolExecBundle struct {
	result toolExecResult
	output agentloop.ToolOutput
	err    error
}

type failureKey struct{ name, args string }

func (s *loopState) executeBatch(ctx context.Context, calls []output.LLMToolCall) []toolExecResult {
	if len(calls) == 0 {
		return nil
	}
	if len(calls) == 1 || !allReadOnly(calls) {
		return s.executeSerial(ctx, calls)
	}
	return s.executeConcurrent(ctx, calls)
}

func (s *loopState) executeSerial(ctx context.Context, calls []output.LLMToolCall) []toolExecResult {
	out := make([]toolExecResult, len(calls))
	for i, tc := range calls {
		s.emitToolCall(ctx, tc)
		bundle := s.executeOneWithFailures(ctx, tc, s.failures)
		out[i] = bundle.result
		out[i].call = tc
		out[i].output = bundle.output
		out[i].err = bundle.err
	}
	return out
}

func (s *loopState) executeConcurrent(ctx context.Context, calls []output.LLMToolCall) []toolExecResult {
	const sem = 8
	gate := make(chan struct{}, sem)
	bundles := make([]toolExecBundle, len(calls))
	var wg sync.WaitGroup

	locals := make([]map[failureKey]int, len(calls))
	for i, tc := range calls {
		lf := make(map[failureKey]int, len(s.failures))
		for k, v := range s.failures {
			lf[k] = v
		}
		locals[i] = lf
		wg.Add(1)
		gate <- struct{}{}
		go func(idx int, c output.LLMToolCall, f map[failureKey]int) {
			defer wg.Done()
			defer func() { <-gate }()
			bundles[idx] = s.executeOneWithFailures(ctx, c, f)
		}(i, tc, lf)
	}
	wg.Wait()
	for _, lf := range locals {
		for k, v := range lf {
			if v > s.failures[k] {
				s.failures[k] = v
			}
		}
	}
	out := make([]toolExecResult, len(calls))
	for i, tc := range calls {
		s.emitToolCall(ctx, tc)
		out[i] = bundles[i].result
		out[i].call = tc
		out[i].output = bundles[i].output
		out[i].err = bundles[i].err
	}
	return out
}

func (s *loopState) executeOneWithFailures(
	ctx context.Context,
	tc output.LLMToolCall,
	failures map[failureKey]int,
) toolExecBundle {
	key := failureKey{name: tc.Name, args: string(tc.Arguments)}
	t, ok := s.tools[tc.Name]
	if !ok {
		content := fmt.Sprintf("unknown tool: %s", tc.Name)
		return toolExecBundle{
			result: toolExecResult{callID: tc.ID, content: content},
			output: agentloop.ToolOutput{Content: content},
		}
	}
	out, err := t.Execute(ctx, tc)
	if err != nil {
		failures[key]++
		msg := fmt.Sprintf("tool error: %v", err)
		if failures[key] >= s.cfg.MaxToolFailures {
			return toolExecBundle{
				result: toolExecResult{callID: tc.ID, content: msg + " (max retries exceeded)", abort: true},
				output: agentloop.ToolOutput{Content: msg},
				err:    err,
			}
		}
		return toolExecBundle{
			result: toolExecResult{callID: tc.ID, content: msg},
			output: agentloop.ToolOutput{Content: msg},
			err:    err,
		}
	}
	delete(failures, key)
	if out.StopReason != "" {
		return toolExecBundle{
			result: toolExecResult{
				callID:  tc.ID,
				content: out.Content,
				abort:   true,
				stop:    out.StopReason,
			},
			output: out,
		}
	}
	return toolExecBundle{
		result: toolExecResult{callID: tc.ID, content: out.Content, abort: out.Abort},
		output: out,
	}
}

func allReadOnly(calls []output.LLMToolCall) bool {
	for _, c := range calls {
		if !readOnlyTools[c.Name] {
			return false
		}
	}
	return true
}
