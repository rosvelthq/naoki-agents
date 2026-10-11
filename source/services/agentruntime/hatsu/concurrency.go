package hatsu

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime"
)

type toolExecResult struct {
	callID  string
	call    llm.ToolCall
	content string
	output  agentruntime.ToolOutput
	err     error
	abort   bool
	stop    agentruntime.StopReason
}

type toolExecBundle struct {
	result toolExecResult
	output agentruntime.ToolOutput
	err    error
}

type failureKey struct{ name, args string }

func (s *loopState) executeBatch(ctx context.Context, calls []llm.ToolCall) []toolExecResult {
	if len(calls) == 0 {
		return nil
	}
	if len(calls) == 1 || !s.allReadOnly(calls) {
		return s.executeSerial(ctx, calls)
	}
	return s.executeConcurrent(ctx, calls)
}

func (s *loopState) executeSerial(ctx context.Context, calls []llm.ToolCall) []toolExecResult {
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

func (s *loopState) executeConcurrent(ctx context.Context, calls []llm.ToolCall) []toolExecResult {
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
		go func(idx int, c llm.ToolCall, f map[failureKey]int) {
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
	tc llm.ToolCall,
	failures map[failureKey]int,
) toolExecBundle {
	key := failureKey{name: tc.Name, args: string(tc.Arguments)}
	t, ok := s.tools[tc.Name]
	if !ok {
		content := fmt.Sprintf("unknown tool: %s", tc.Name)
		return toolExecBundle{
			result: toolExecResult{callID: tc.ID, content: content},
			output: agentruntime.ToolOutput{Content: content},
		}
	}
	out, err := t.Execute(ctx, tc)
	if err != nil {
		failures[key]++
		msg := fmt.Sprintf("tool error: %v", err)
		if failures[key] >= s.cfg.MaxToolFailures {
			return toolExecBundle{
				result: toolExecResult{callID: tc.ID, content: msg + " (max retries exceeded)", abort: true},
				output: agentruntime.ToolOutput{Content: msg},
				err:    err,
			}
		}
		return toolExecBundle{
			result: toolExecResult{callID: tc.ID, content: msg},
			output: agentruntime.ToolOutput{Content: msg},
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

func (s *loopState) allReadOnly(calls []llm.ToolCall) bool {
	readOnly := make(map[string]struct{}, len(s.cfg.ReadOnlyTools))
	for _, name := range s.cfg.ReadOnlyTools {
		readOnly[name] = struct{}{}
	}
	for _, c := range calls {
		if _, ok := readOnly[c.Name]; !ok {
			return false
		}
	}
	return true
}
