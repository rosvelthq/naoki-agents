// Package user provides interactive tools for human-in-the-loop workflows:
// ask_user, show_diff, and present_plan.
package user

import (
	"io"

	"codara/core/lib/tools"
)

// RegisterUser adds the user-communication tools to the sink.
// stdin is read for user responses; stderr is used for interactive prompts
// so they don't interleave with the runner's stdout tool log.
func RegisterUser(sink tools.Sink, stdin io.Reader, stderr io.Writer) {
	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "ask_user",
			Category:    "user",
			Description: "Pause execution and ask the user a question. Use when the task is ambiguous, a destructive operation needs confirmation, or you need information not available in the codebase. Returns the user's response.",
			Parameters: []tools.Param{
				{Name: "question", Type: "string", Description: "The question to ask the user.", Required: true},
			},
		},
		Execute: makeAskUser(stdin, stderr),
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "show_diff",
			Category:    "user",
			Description: "Compute and display a unified diff between two strings. Use before edit_file to preview a change. Returns the diff output.",
			Parameters: []tools.Param{
				{Name: "original", Type: "string", Description: "The original content.", Required: true},
				{Name: "modified", Type: "string", Description: "The modified content.", Required: true},
				{Name: "filename", Type: "string", Description: "Filename shown in the diff header (optional)."},
			},
		},
		Execute: showDiff,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "present_plan",
			Category:    "user",
			Description: "Show the user a step-by-step plan and ask for approval before executing. Returns 'approved', 'rejected — do not proceed', or 'feedback: <user input>'.",
			Parameters: []tools.Param{
				{Name: "steps", Type: "string", Description: "Newline-separated list of planned steps.", Required: true},
				{Name: "context", Type: "string", Description: "Optional background or goal description shown above the steps."},
				{Name: "question", Type: "string", Description: "Deprecated alias for context; accepted for compatibility."},
			},
		},
		Execute: makePresentPlan(stdin, stderr),
	})
}
