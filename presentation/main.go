// POC: Autonomous coding agent — agent loop wired with core, LLM adapter (Anthropic or Gemini), system tools.
package main

import (
	"fmt"
	"os"
	"strings"

	"codara/adapters/anthropic"
	"codara/adapters/gemini"
	"codara/adapters/system"
	"codara/core"
)

const systemPrompt = `You are an autonomous coding agent. You have access to the following tools:

- read_file: read a file. Respond with JSON: {"action": "read_file", "path": "<path>"}
- write_file: write content to a file. Respond with JSON: {"action": "write_file", "path": "<path>", "content": "<content>"}
- run_command: run a shell command. Respond with JSON: {"action": "run_command", "command": "<command>"}
- done: when the task is complete. Respond with JSON: {"action": "done"}

Rules:
- Respond ONLY with a single JSON object for the next action. No explanation before or after.
- One action per message. Repeat step-by-step until the task is done.
- For write_file, "content" must be the full file content (you can use \n for newlines).
- When finished, respond with {"action": "done"}.`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: %s \"<task>\"\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  Set CODARA_LLM=anthropic (default) or CODARA_LLM=gemini. Gemini uses free model (GEMINI_API_KEY).\n")
		os.Exit(1)
	}
	task := strings.Join(os.Args[1:], " ")

	ctx := core.NewContextManager(systemPrompt, task)
	llm := strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM")))
	if llm == "" {
		llm = "anthropic"
	}
	fmt.Println("Task:", task)
	fmt.Println("LLM:", llm)
	fmt.Println("---")

	for {
		var response string
		var err error
		switch llm {
		case "gemini":
			response, err = gemini.Call(ctx)
		default:
			response, err = anthropic.Call(ctx)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "llm error: %v\n", err)
			os.Exit(1)
		}

		ctx.AddAssistant(response)
		fmt.Println("[assistant]", response)

		action, err := core.ParseAction(response)
		if err != nil {
			ctx.AddUser(fmt.Sprintf("Failed to parse your response as JSON: %v. Reply with a valid JSON action only.", err))
			continue
		}

		if action.Action == "done" || action.Done {
			fmt.Println("Agent finished.")
			break
		}

		result := system.ExecuteTool(action)
		fmt.Println("[tool result]", result)
		ctx.AddUser(fmt.Sprintf("Tool result:\n%s", result))
	}
}
