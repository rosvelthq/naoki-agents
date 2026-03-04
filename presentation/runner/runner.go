// Package runner provides the shared agent loop and display helpers for Codara entrypoints.
package runner

import (
	"encoding/json"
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
Call one tool at a time, step by step. When finished, call the "done" tool with a summary.

Safety guidelines:
- Before executing a multi-step plan, call present_plan with your intended steps so the user can approve or redirect.
- Before destructive operations (deleting files, overwriting large amounts of code, running risky commands), call ask_user to confirm.
- Use show_diff to preview edits before applying them when the change is non-trivial.
- If the task is ambiguous or you lack necessary information, call ask_user rather than guessing.`

// FallbackSystemPromptPrefix is used when the adapter returns raw text (mock, claudecode).
// Callers append toolsProvider.SystemPrompt() for the full system prompt.
const FallbackSystemPromptPrefix = `You are an autonomous coding agent (director). You do NOT execute anything yourself.
The system will execute your chosen actions for you. You have access to the following tools.

Rules:
- Respond ONLY with a single JSON object for the next action. No explanation before or after.
- One action per message. Repeat step-by-step until the task is done.
- Use the "tool" and "params" format shown below.
- When finished, respond with {"tool": "done", "params": {"summary": "<what you accomplished>"}}
- Before executing a multi-step plan, call present_plan with your intended steps so the user can approve.
- Before destructive operations (deleting files, overwriting large amounts of code, running risky commands), call ask_user to confirm.
- Use show_diff to preview edits before applying them when the change is non-trivial.
- If the task is ambiguous or you lack necessary information, call ask_user rather than guessing.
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

const (
	maxParseFailures      = 2
	maxConsecToolFailures = 3
)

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

	// Consecutive parse-failure counter (fallback path only).
	parseFailures := 0

	// Consecutive same-tool-and-params failure tracking.
	var lastFailKey string
	consecToolFails := 0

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
					printDone(w, call.Params)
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

				if abort, abortErr := trackToolFailure(&lastFailKey, &consecToolFails, call, result); abort {
					return false, abortErr
				}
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
				parseFailures++
				msg := parseFailureFeedback(err, text)
				if parseFailures >= maxParseFailures {
					return false, fmt.Errorf("parse failed %d consecutive times, last error: %v", parseFailures, err)
				}
				ctx.AddUser(msg)
				continue
			}
			parseFailures = 0

			if call.Tool == "done" {
				printDone(w, call.Params)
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

			if abort, abortErr := trackToolFailure(&lastFailKey, &consecToolFails, *call, result); abort {
				return false, abortErr
			}
		}
	}
}

func parseFailureFeedback(err error, raw string) string {
	base := "Reply with exactly one JSON object: {\"tool\": \"<name>\", \"params\": {...}} or {\"tool\": \"done\", \"params\": {\"summary\": \"...\"}}. No code blocks, no file contents, no other text."
	trimmed := strings.TrimSpace(raw)
	errText := strings.ToLower(err.Error())
	if strings.Contains(errText, "unexpected end of json input") {
		return "Failed to parse (response truncated). " + base + " For large write_file content, use shorter payloads or edit_file in chunks."
	}
	if trimmed != "" && !strings.HasPrefix(trimmed, "{") {
		return "Your reply was not valid JSON (you may have output code or file content). " + base
	}
	return "Failed to parse your response as JSON: " + err.Error() + ". " + base
}

// printDone displays the done banner and optional summary from the agent's done call.
func printDone(w io.Writer, params map[string]interface{}) {
	fmt.Fprintln(w, Style("✓ Agent finished.", AnsiGreen))
	if summary, _ := params["summary"].(string); summary != "" {
		fmt.Fprintln(w, IndentBlock(summary))
	}
	if files, _ := params["files_modified"].(string); files != "" {
		fmt.Fprintln(w, Style("  Files modified:", AnsiDim))
		fmt.Fprintln(w, IndentBlock(files))
	}
	if cmds, _ := params["commands_run"].(string); cmds != "" {
		fmt.Fprintln(w, Style("  Commands run:", AnsiDim))
		fmt.Fprintln(w, IndentBlock(cmds))
	}
	fmt.Fprintln(w)
}

// trackToolFailure updates the consecutive-failure counter and returns (true, err) when
// the same tool+params has failed maxConsecToolFailures times in a row.
func trackToolFailure(lastKey *string, count *int, call tools.Call, result tools.Result) (abort bool, err error) {
	if result.Success {
		*lastKey = ""
		*count = 0
		return false, nil
	}
	key := callKey(call)
	if key == *lastKey {
		*count++
	} else {
		*lastKey = key
		*count = 1
	}
	if *count >= maxConsecToolFailures {
		return true, fmt.Errorf("tool %q failed %d consecutive times with the same params, aborting", call.Tool, *count)
	}
	return false, nil
}

// callKey returns a stable string identity for a tool call used to detect repeated failures.
func callKey(call tools.Call) string {
	b, _ := json.Marshal(call.Params)
	return call.Tool + ":" + string(b)
}
