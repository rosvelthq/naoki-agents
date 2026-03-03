// Package runner provides the shared agent loop and display helpers for Codara entrypoints.
package runner

import (
	"fmt"
	"io"
	"os"
	"strings"

	"codara/core/lib/audit"
	"codara/core/lib/chat"
	"codara/core/lib/tools"
	"codara/core/ports"
)

const (
	AnsiReset   = "\033[0m"
	AnsiDim     = "\033[2m"
	AnsiBold    = "\033[1m"
	AnsiCyan    = "\033[36m"
	AnsiGreen   = "\033[32m"
	AnsiYellow  = "\033[33m"
	AnsiMagenta = "\033[35m"
)

// NativeToolUseSystemPrompt is used when the adapter supports native tool-use APIs.
const NativeToolUseSystemPrompt = `You are an autonomous coding agent. Use the provided tools to complete the task.
Call one tool at a time, step by step. When finished, call the "done" tool with a summary.`

// FallbackSystemPromptPrefix is used when the adapter returns raw text (mock, claudecode).
// Callers append toolsProvider.SystemPrompt() for the full system prompt.
const FallbackSystemPromptPrefix = `You are an autonomous coding agent (director). You do NOT execute anything yourself.
The system will execute your chosen actions for you. You have access to the following tools.

Rules:
- Respond ONLY with a single JSON object for the next action. No explanation before or after.
- One action per message. Repeat step-by-step until the task is done.
- Use the "tool" and "params" format shown below.
- When finished, respond with {"tool": "done", "params": {"summary": "<what you accomplished>"}}
- NEVER ask the user to approve file writes or permissions. The system runs your tool calls automatically. To create or edit files, output a write_file or edit_file JSON call with the correct params; do not output any prose or requests for approval.
`

// Style returns the label with ANSI color when CODARA_NO_COLOR is unset.
func Style(label, color string) string {
	if os.Getenv("CODARA_NO_COLOR") != "" {
		return label
	}
	return color + label + AnsiReset
}

// IndentBlock prefixes each line with "  │ ".
func IndentBlock(s string) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i := range lines {
		lines[i] = "  │ " + lines[i]
	}
	return strings.Join(lines, "\n")
}

// RunTask runs the agent loop until the agent calls "done", maxToolCalls is reached, or an error occurs.
// All output is written to w. Returns done=true when the agent finished with "done", done=false when
// max tool calls was reached, and err for agent/complete failures.
func RunTask(
	ctx *chat.ContextManager,
	agent ports.Agent,
	toolsProvider tools.Provider,
	actionValidator *tools.ActionValidator,
	auditLog *audit.Logger,
	maxToolCalls int,
	w io.Writer,
) (done bool, err error) {
	toolCallCount := 0
	for {
		resp, err := agent.Complete(ctx)
		if err != nil {
			return false, err
		}

		auditLog.Log(audit.EventDirectorResponse, map[string]interface{}{"response_len": len(resp.Text())})

		if resp.HasToolUse() {
			ctx.AddResponse(resp)

			if text := resp.Text(); text != "" {
				fmt.Fprintln(w, Style("▸ ASSISTANT", AnsiCyan))
				fmt.Fprintln(w, IndentBlock(text))
				fmt.Fprintln(w)
			}

			var resultParts []chat.Part
			for _, p := range resp.ToolUseParts() {
				call := tools.Call{
					ID:     p.ToolUseID,
					Tool:   p.ToolName,
					Params: p.ToolInput,
				}

				if call.Tool == "done" {
					fmt.Fprintln(w, Style("✓ Agent finished.", AnsiGreen))
					fmt.Fprintln(w)
					return true, nil
				}

				if err := actionValidator.Validate(call); err != nil {
					auditLog.Log(audit.EventValidationReject, map[string]interface{}{"tool": call.Tool, "reason": err.Error()})
					fmt.Fprintln(w, Style("◉ REJECTED", AnsiYellow), Style("("+call.Tool+")", AnsiDim))
					fmt.Fprintln(w, IndentBlock(err.Error()))
					fmt.Fprintln(w)
					resultParts = append(resultParts, chat.ToolResultPart(call.ID, call.Tool, fmt.Sprintf("rejected: %v", err), true))
					continue
				}
				auditLog.Log(audit.EventValidationAccept, map[string]interface{}{"tool": call.Tool})

				if toolCallCount >= maxToolCalls {
					capMsg := fmt.Sprintf("Max tool calls (%d) reached. Stopping.", maxToolCalls)
					fmt.Fprintln(w, capMsg)
					return false, nil
				}
				toolCallCount++

				result := toolsProvider.Execute(call)
				auditLog.Log(audit.EventExecution, map[string]interface{}{"tool": result.Tool, "success": result.Success})

				fmt.Fprintln(w, Style("◉ TOOL RESULT", AnsiGreen), Style("("+result.Tool+")", AnsiDim))
				fmt.Fprintln(w, IndentBlock(result.Output))
				fmt.Fprintln(w)

				resultParts = append(resultParts, chat.ToolResultPart(call.ID, call.Tool, result.Output, !result.Success))
			}

			ctx.AddToolResults(resultParts)
		} else {
			text := resp.Text()
			ctx.AddAssistant(text)

			fmt.Fprintln(w, Style("▸ ASSISTANT", AnsiCyan))
			fmt.Fprintln(w, IndentBlock(text))
			fmt.Fprintln(w)

			call, err := tools.ParseCall(text)
			if err != nil {
				ctx.AddUser(fmt.Sprintf("Failed to parse your response as JSON: %v. Reply with a valid JSON object with \"tool\" and \"params\" only.", err))
				continue
			}

			if call.Tool == "done" {
				fmt.Fprintln(w, Style("✓ Agent finished.", AnsiGreen))
				fmt.Fprintln(w)
				return true, nil
			}

			if err := actionValidator.Validate(*call); err != nil {
				rejectMsg := fmt.Sprintf("Action rejected: %v. Reply with a valid action.", err)
				ctx.AddUser(rejectMsg)
				auditLog.Log(audit.EventValidationReject, map[string]interface{}{"tool": call.Tool, "reason": err.Error()})
				fmt.Fprintln(w, Style("◉ REJECTED", AnsiYellow), Style("(validation)", AnsiDim))
				fmt.Fprintln(w, IndentBlock(rejectMsg))
				fmt.Fprintln(w)
				continue
			}
			auditLog.Log(audit.EventValidationAccept, map[string]interface{}{"tool": call.Tool})

			if toolCallCount >= maxToolCalls {
				capMsg := fmt.Sprintf("Max tool calls (%d) reached. Stopping.", maxToolCalls)
				ctx.AddUser(capMsg)
				fmt.Fprintln(w, capMsg)
				return false, nil
			}
			toolCallCount++

			result := toolsProvider.Execute(*call)
			auditLog.Log(audit.EventExecution, map[string]interface{}{"tool": result.Tool, "success": result.Success})

			fmt.Fprintln(w, Style("◉ TOOL RESULT", AnsiGreen), Style("("+result.Tool+")", AnsiDim))
			fmt.Fprintln(w, IndentBlock(result.Output))
			fmt.Fprintln(w)

			ctx.AddUser(fmt.Sprintf("Tool result (%s): %s", result.Tool, result.Output))
		}
	}
}
