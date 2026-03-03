package user

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func makeAskUser(stdin io.Reader, stderr io.Writer) tools.Func {
	return func(p map[string]interface{}) tools.Result {
		question := params.PStr(p, "question")
		if question == "" {
			return tools.Fail("ask_user", "question param is required")
		}

		fmt.Fprintf(stderr, "\n%s %s\n%s ", stylePrompt("?"), question, stylePrompt(">"))

		scanner := bufio.NewScanner(stdin)
		if scanner.Scan() {
			answer := strings.TrimSpace(scanner.Text())
			if answer == "" {
				return tools.Ok("ask_user", "(no response)")
			}
			return tools.Ok("ask_user", "%s", answer)
		}
		if err := scanner.Err(); err != nil {
			return tools.Fail("ask_user", "failed to read response: %v", err)
		}
		return tools.Fail("ask_user", "stdin closed before user responded")
	}
}
