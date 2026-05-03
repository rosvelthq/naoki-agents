package helpers

// MergeGitTerminalPrompt copies m and ensures GIT_TERMINAL_PROMPT defaults to "0".
func MergeGitTerminalPrompt(m map[string]string) map[string]string {
	out := make(map[string]string, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	if _, ok := out["GIT_TERMINAL_PROMPT"]; !ok {
		out["GIT_TERMINAL_PROMPT"] = "0"
	}
	return out
}
