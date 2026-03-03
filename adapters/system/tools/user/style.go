package user

import "os"

// stylePrompt applies a bold/cyan color to interactive terminal prompts when color is enabled.
// Writing directly to stderr, so we can't reuse runner.Style — replicate the minimal logic here.
func stylePrompt(s string) string {
	if os.Getenv("CODARA_NO_COLOR") != "" {
		return s
	}
	return "\033[36m" + s + "\033[0m"
}
