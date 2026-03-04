package user

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func makePresentPlan(stdin io.Reader, stderr io.Writer) tools.Func {
	return func(p map[string]interface{}) tools.Result {
		steps := params.PStr(p, "steps")
		context := params.PStr(p, "context")
		// Compatibility alias for weaker models that incorrectly send
		// {"question": "..."} with present_plan.
		if context == "" {
			context = params.PStr(p, "question")
		}

		if steps == "" {
			return tools.Fail("present_plan", "steps param is required")
		}

		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, stylePrompt("─── Proposed Plan ───────────────────────────────────"))
		if context != "" {
			fmt.Fprintln(stderr, context)
			fmt.Fprintln(stderr)
		}
		for _, line := range strings.Split(steps, "\n") {
			fmt.Fprintln(stderr, "  "+line)
		}
		fmt.Fprintln(stderr, stylePrompt("─────────────────────────────────────────────────────"))
		fmt.Fprint(stderr, stylePrompt("Approve? (yes / no / feedback): "))

		scanner := bufio.NewScanner(stdin)
		if scanner.Scan() {
			response := strings.TrimSpace(scanner.Text())
			lower := strings.ToLower(response)
			switch lower {
			case "yes", "y", "approve", "ok":
				return tools.Ok("present_plan", "approved")
			case "no", "n", "reject", "cancel":
				return tools.Ok("present_plan", "rejected — do not proceed")
			default:
				if response == "" {
					return tools.Ok("present_plan", "approved")
				}
				return tools.Ok("present_plan", "feedback: %s", response)
			}
		}
		if err := scanner.Err(); err != nil {
			return tools.Fail("present_plan", "failed to read response: %v", err)
		}
		return tools.Fail("present_plan", "stdin closed before user responded")
	}
}
