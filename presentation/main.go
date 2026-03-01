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

// ANSI styling (no-op if not a TTY; set CODARA_NO_COLOR=1 to disable)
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

// systemPromptPrefix instructs the director (LLM). The director has no direct OS/FS/network access;
// it only outputs JSON actions. The CLI validates and executes them (sole executor).
const systemPromptPrefix = `You are an autonomous coding agent (director). You do NOT execute anything yourself.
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
		fmt.Fprintf(os.Stderr, "  CODARA_USE_DIRECTOR=true (default) — LLM is director-only (reasoning); CLI is sole executor.\n")
		fmt.Fprintf(os.Stderr, "  CODARA_PATH_ROOT=dir — restrict path params to this root. CODARA_MAX_TOOL_CALLS=N (default 200).\n")
		fmt.Fprintf(os.Stderr, "  CODARA_AUDIT_LOG=1|stderr|path — structured JSON audit log (stderr or file).\n")
		os.Exit(1)
	}
	if v := os.Getenv("CODARA_USE_DIRECTOR"); v == "false" || v == "0" {
		fmt.Fprintf(os.Stderr, "Director is required for this agent. Set CODARA_USE_DIRECTOR=true or unset to run.\n")
		os.Exit(1)
	}
	task := strings.Join(os.Args[1:], " ")

	// Wire adapters to ports: composite tool provider (extensible — add more adapters via AddProvider)
	toolsProvider := tools.NewRegistryBuilder().
		AddProvider(system.NewRegistry()).
		Build()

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

	var agent ports.Agent
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM"))) {
	case "claudecode":
		agent = claudecodeAgent.New()
	case "claude-code":
		agent = anthropicAgent.NewCode()
	case "gemini":
		agent = geminiAgent.New()
	case "mock":
		agent = mockAgent.New()
	case "anthropic":
		agent = anthropicAgent.New()
	default:
		agent = anthropicAgent.NewCode()
	}

	systemPrompt := systemPromptPrefix + "\n" + toolsProvider.SystemPrompt()
	ctx := chat.NewContextManager(systemPrompt, task)

	// Header
	fmt.Println()
	fmt.Println(style("┌────────────────────────────────────────", ansiDim))
	fmt.Printf("  %s %s\n", style("Task", ansiBold), task)
	fmt.Printf("  %s %s\n", style("LLM", ansiBold), llmEnv())
	fmt.Println(style("└────────────────────────────────────────", ansiDim))
	fmt.Println()

	for {
		response, err := agent.Complete(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "agent error: %v\n", err)
			os.Exit(1)
		}

		ctx.AddAssistant(response)
		auditLog.Log(audit.EventDirectorResponse, map[string]interface{}{"response_len": len(response)})

		// Assistant turn
		fmt.Println(style("▸ ASSISTANT", ansiCyan))
		fmt.Println(indentBlock(response))
		fmt.Println()

		call, err := tools.ParseCall(response)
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

		// Tool result
		fmt.Println(style("◉ TOOL RESULT", ansiGreen), style("("+result.Tool+")", ansiDim))
		fmt.Println(indentBlock(result.Output))
		fmt.Println()

		ctx.AddUser(fmt.Sprintf("Tool result (%s): %s", result.Tool, result.Output))
	}
}

func llmEnv() string {
	s := strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM")))
	if s == "" {
		return "claude-code"
	}
	return s
}
