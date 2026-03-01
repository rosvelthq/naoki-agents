// POC: Autonomous coding agent — agent loop wired with core (lib + ports), LLM adapter (Anthropic or Gemini), system tools.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	anthropicAgent "codara/adapters/anthropic/agent"
	claudecodeAgent "codara/adapters/claudecode/agent"
	geminiAgent "codara/adapters/gemini/agent"
	mockAgent "codara/adapters/mock/agent"
	"codara/adapters/system"
	"codara/core/lib/audit"
	"codara/core/lib/chat"
	"codara/core/lib/tools"
	"codara/core/ports"
)

const (
	ansiReset   = "\033[0m"
	ansiDim     = "\033[2m"
	ansiBold    = "\033[1m"
	ansiCyan    = "\033[36m"
	ansiGreen   = "\033[32m"
	ansiYellow  = "\033[33m"
	ansiMagenta = "\033[35m"
)

func style(label, color string) string {
	if os.Getenv("CODARA_NO_COLOR") != "" {
		return label
	}
	return color + label + ansiReset
}

func indentBlock(s string) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i := range lines {
		lines[i] = "  │ " + lines[i]
	}
	return strings.Join(lines, "\n")
}

// nativeToolUseSystemPrompt is used when the adapter supports native tool-use APIs.
const nativeToolUseSystemPrompt = `You are an autonomous coding agent. Use the provided tools to complete the task.
Call one tool at a time, step by step. When finished, call the "done" tool with a summary.`

// fallbackSystemPrompt is used when the adapter returns raw text (mock, claudecode).
const fallbackSystemPrompt = `You are an autonomous coding agent (director). You do NOT execute anything yourself.
The system will execute your chosen actions for you. You have access to the following tools.

Rules:
- Respond ONLY with a single JSON object for the next action. No explanation before or after.
- One action per message. Repeat step-by-step until the task is done.
- Use the "tool" and "params" format shown below.
- When finished, respond with {"tool": "done", "params": {"summary": "<what you accomplished>"}}
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: %s \"<task>\"\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  CODARA_LLM=claudecode|claude-code|anthropic|gemini|mock (default: claude-code). claudecode = Claude Code product via CLI.\n")
		fmt.Fprintf(os.Stderr, "  CODARA_PATH_ROOT=dir — restrict path params to this root. CODARA_MAX_TOOL_CALLS=N (default 200).\n")
		fmt.Fprintf(os.Stderr, "  CODARA_AUDIT_LOG=1|stderr|path — structured JSON audit log (stderr or file).\n")
		os.Exit(1)
	}
	task := strings.Join(os.Args[1:], " ")

	toolsProvider := tools.NewRegistryBuilder().
		AddProvider(system.NewRegistry()).
		Build()

	specs := toolsProvider.Specs()

	actionValidator := tools.NewValidator(toolsProvider, tools.ValidatorOpts{
		PathRoot: os.Getenv("CODARA_PATH_ROOT"),
	})

	auditLog := audit.FromEnv()
	maxToolCalls := 200
	if n := os.Getenv("CODARA_MAX_TOOL_CALLS"); n != "" {
		if v, err := strconv.Atoi(n); err == nil && v > 0 {
			maxToolCalls = v
		}
	}
	toolCallCount := 0

	nativeToolUse := false
	var agent ports.Agent
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM"))) {
	case "claudecode":
		agent = claudecodeAgent.New()
	case "anthropic":
		agent = anthropicAgent.New(specs)
		nativeToolUse = true
	case "gemini":
		agent = geminiAgent.New(specs)
		nativeToolUse = true
	case "mock":
		agent = mockAgent.New()
	case "claude-code":
		agent = anthropicAgent.NewCode(specs)
		nativeToolUse = true
	default:
		agent = anthropicAgent.NewCode(specs)
		nativeToolUse = true
	}

	var systemPrompt string
	if nativeToolUse {
		systemPrompt = nativeToolUseSystemPrompt
	} else {
		systemPrompt = fallbackSystemPrompt + "\n" + toolsProvider.SystemPrompt()
	}
	ctx := chat.NewContextManager(systemPrompt, task)

	// Header
	fmt.Println()
	fmt.Println(style("┌────────────────────────────────────────", ansiDim))
	fmt.Printf("  %s %s\n", style("Task", ansiBold), task)
	fmt.Printf("  %s %s\n", style("LLM", ansiBold), llmEnv())
	if nativeToolUse {
		fmt.Printf("  %s native tool-use API\n", style("Mode", ansiBold))
	} else {
		fmt.Printf("  %s text fallback (ParseCall)\n", style("Mode", ansiBold))
	}
	fmt.Println(style("└────────────────────────────────────────", ansiDim))
	fmt.Println()

	for {
		resp, err := agent.Complete(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "agent error: %v\n", err)
			os.Exit(1)
		}

		auditLog.Log(audit.EventDirectorResponse, map[string]interface{}{"response_len": len(resp.Text())})

		if resp.HasToolUse() {
			// --- Native tool-use path ---
			ctx.AddResponse(resp)

			if text := resp.Text(); text != "" {
				fmt.Println(style("▸ ASSISTANT", ansiCyan))
				fmt.Println(indentBlock(text))
				fmt.Println()
			}

			var resultParts []chat.Part
			for _, p := range resp.ToolUseParts() {
				call := tools.Call{
					ID:     p.ToolUseID,
					Tool:   p.ToolName,
					Params: p.ToolInput,
				}

				if call.Tool == "done" {
					fmt.Println(style("✓ Agent finished.", ansiGreen))
					fmt.Println()
					return
				}

				if err := actionValidator.Validate(call); err != nil {
					auditLog.Log(audit.EventValidationReject, map[string]interface{}{"tool": call.Tool, "reason": err.Error()})
					fmt.Println(style("◉ REJECTED", ansiYellow), style("("+call.Tool+")", ansiDim))
					fmt.Println(indentBlock(err.Error()))
					fmt.Println()
					resultParts = append(resultParts, chat.ToolResultPart(call.ID, call.Tool, fmt.Sprintf("rejected: %v", err), true))
					continue
				}
				auditLog.Log(audit.EventValidationAccept, map[string]interface{}{"tool": call.Tool})

				if toolCallCount >= maxToolCalls {
					capMsg := fmt.Sprintf("Max tool calls (%d) reached. Stopping.", maxToolCalls)
					fmt.Fprintln(os.Stderr, capMsg)
					return
				}
				toolCallCount++

				result := toolsProvider.Execute(call)
				auditLog.Log(audit.EventExecution, map[string]interface{}{"tool": result.Tool, "success": result.Success})

				fmt.Println(style("◉ TOOL RESULT", ansiGreen), style("("+result.Tool+")", ansiDim))
				fmt.Println(indentBlock(result.Output))
				fmt.Println()

				resultParts = append(resultParts, chat.ToolResultPart(call.ID, call.Tool, result.Output, !result.Success))
			}

			ctx.AddToolResults(resultParts)
		} else {
			// --- Fallback path (text-only: mock, claudecode) ---
			text := resp.Text()
			ctx.AddAssistant(text)

			fmt.Println(style("▸ ASSISTANT", ansiCyan))
			fmt.Println(indentBlock(text))
			fmt.Println()

			call, err := tools.ParseCall(text)
			if err != nil {
				ctx.AddUser(fmt.Sprintf("Failed to parse your response as JSON: %v. Reply with a valid JSON object with \"tool\" and \"params\" only.", err))
				continue
			}

			if call.Tool == "done" {
				fmt.Println(style("✓ Agent finished.", ansiGreen))
				fmt.Println()
				break
			}

			if err := actionValidator.Validate(*call); err != nil {
				rejectMsg := fmt.Sprintf("Action rejected: %v. Reply with a valid action.", err)
				ctx.AddUser(rejectMsg)
				auditLog.Log(audit.EventValidationReject, map[string]interface{}{"tool": call.Tool, "reason": err.Error()})
				fmt.Println(style("◉ REJECTED", ansiYellow), style("(validation)", ansiDim))
				fmt.Println(indentBlock(rejectMsg))
				fmt.Println()
				continue
			}
			auditLog.Log(audit.EventValidationAccept, map[string]interface{}{"tool": call.Tool})

			if toolCallCount >= maxToolCalls {
				capMsg := fmt.Sprintf("Max tool calls (%d) reached. Stopping.", maxToolCalls)
				ctx.AddUser(capMsg)
				fmt.Fprintln(os.Stderr, capMsg)
				break
			}
			toolCallCount++

			result := toolsProvider.Execute(*call)
			auditLog.Log(audit.EventExecution, map[string]interface{}{"tool": result.Tool, "success": result.Success})

			fmt.Println(style("◉ TOOL RESULT", ansiGreen), style("("+result.Tool+")", ansiDim))
			fmt.Println(indentBlock(result.Output))
			fmt.Println()

			ctx.AddUser(fmt.Sprintf("Tool result (%s): %s", result.Tool, result.Output))
		}
	}
}

func llmEnv() string {
	s := strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM")))
	if s == "" {
		return "claude-code"
	}
	return s
}
