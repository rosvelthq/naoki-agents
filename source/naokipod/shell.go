package main

import "strings"

const terminalShellOverride = "NAOKI_SHELL"

type detectedShell struct {
	Path string
	Why  string
}

// These rules are copied from github.com/my-rv/godo/internal/execshell. That
// package is internal and cannot be imported; nkpod intentionally omits godo's
// caller process-tree detection because a unit has no caller shell to inherit.
var knownShells = map[string]struct{}{
	"sh": {}, "bash": {}, "zsh": {}, "dash": {}, "ksh": {}, "ash": {}, "fish": {}, "nu": {},
	"cmd": {}, "pwsh": {}, "powershell": {},
}

// shellBase recognizes both Unix and Windows paths on every build target.
func shellBase(shell string) string {
	base := shell
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(base), ".exe")
}

func isKnownShell(shell string) bool {
	_, ok := knownShells[shellBase(shell)]
	return ok
}

func interactiveShellArgs(shell string) []string {
	switch shellBase(shell) {
	case "pwsh", "powershell":
		return []string{"-NoLogo"}
	default:
		return nil
	}
}
