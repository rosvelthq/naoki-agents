package project

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"codara/core/lib/tools"
)

type runtimeProbe struct {
	name    string
	command string
	args    []string
}

var runtimeProbes = []runtimeProbe{
	{"Go", "go", []string{"version"}},
	{"Node.js", "node", []string{"--version"}},
	{"Python", "python3", []string{"--version"}},
	{"Rust", "rustc", []string{"--version"}},
	{"Java", "java", []string{"-version"}},
	{"Ruby", "ruby", []string{"--version"}},
	{"PHP", "php", []string{"--version"}},
}

func environmentInfo(_ map[string]interface{}) tools.Result {
	var b strings.Builder

	b.WriteString(fmt.Sprintf("OS:   %s\n", runtime.GOOS))
	b.WriteString(fmt.Sprintf("Arch: %s\n", runtime.GOARCH))
	b.WriteString(fmt.Sprintf("CPUs: %d\n", runtime.NumCPU()))
	b.WriteString("\nRuntimes:\n")

	found := 0
	for _, probe := range runtimeProbes {
		out, err := exec.Command(probe.command, probe.args...).CombinedOutput()
		if err != nil {
			continue
		}
		version := strings.TrimSpace(strings.Split(string(out), "\n")[0])
		b.WriteString(fmt.Sprintf("  %s: %s\n", probe.name, version))
		found++
	}

	if found == 0 {
		b.WriteString("  (none detected)\n")
	}

	return tools.Ok("environment_info", "%s", strings.TrimSpace(b.String()))
}
