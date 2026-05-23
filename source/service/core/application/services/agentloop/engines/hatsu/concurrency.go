package hatsu

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

var readOnlyTools = map[string]bool{
	"read_file":    true,
	"list_dir":     true,
	"grep":         true,
	"git_status":   true,
	"git_diff":     true,
	"web_search":   true,
	"web_fetch":    true,
	"http_request": true,
}

type toolExecResult struct {
	callID  string
	content string
	abort   bool
	stop    agentloop.StopReason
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
		out[i] = s.executeOne(ctx, tc)
	}
	return out
}

func (s *loopState) executeConcurrent(ctx context.Context, calls []output.LLMToolCall) []toolExecResult {
	const sem = 8
	gate := make(chan struct{}, sem)
	out := make([]toolExecResult, len(calls))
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
			out[idx] = s.executeOneWithFailures(ctx, c, f)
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
	return out
}

func (s *loopState) executeOne(ctx context.Context, tc output.LLMToolCall) toolExecResult {
	return s.executeOneWithFailures(ctx, tc, s.failures)
}

func (s *loopState) executeOneWithFailures(ctx context.Context, tc output.LLMToolCall, failures map[failureKey]int) toolExecResult {
	key := failureKey{name: tc.Name, args: string(tc.Arguments)}
	t, ok := s.tools[tc.Name]
	if !ok {
		return toolExecResult{callID: tc.ID, content: fmt.Sprintf("unknown tool: %s", tc.Name)}
	}
	out, err := t.Execute(ctx, tc)
	if err != nil {
		failures[key]++
		msg := fmt.Sprintf("tool error: %v", err)
		if failures[key] >= s.cfg.MaxToolFailures {
			return toolExecResult{callID: tc.ID, content: msg + " (max retries exceeded)", abort: true}
		}
		return toolExecResult{callID: tc.ID, content: msg}
	}
	delete(failures, key)
	if out.StopReason != "" {
		return toolExecResult{
			callID:  tc.ID,
			content: out.Content,
			abort:   true,
			stop:    out.StopReason,
		}
	}
	return toolExecResult{callID: tc.ID, content: out.Content, abort: out.Abort}
}

func allReadOnly(calls []output.LLMToolCall) bool {
	for _, c := range calls {
		if !readOnlyTools[c.Name] {
			return false
		}
	}
	return true
}
