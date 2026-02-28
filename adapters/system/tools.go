package system
/* 
import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"codara/core"
)

// Deprecated: Use NewRegistry(), Registry.Execute(core.ToolCall), and the tools in fs.go/shell.go
// instead. This file is kept for backward compatibility only.

// ReadFile reads a file and returns its contents or an error string.
func ReadFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("error reading %s: %v", path, err)
	}
	return string(data)
}

// WriteFile writes content to a file and returns a result message.
func WriteFile(path, content string) string {
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return fmt.Sprintf("error writing %s: %v", path, err)
	}
	return fmt.Sprintf("wrote %s (%d bytes)", path, len(content))
}

// RunCommand runs a shell command and returns combined stdout/stderr.
func RunCommand(command string) string {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		return "error: empty command"
	}
	cmd := exec.Command(parts[0], parts[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("command failed: %v\noutput:\n%s", err, string(out))
	}
	return string(out)
}

// ExecuteTool runs the tool indicated by the action and returns the result.
func ExecuteTool(a *core.Action) string {
	switch a.Action {
	case "read_file":
		return ReadFile(a.Path)
	case "write_file":
		return WriteFile(a.Path, a.Content)
	case "run_command":
		return RunCommand(a.Command)
	default:
		return fmt.Sprintf("unknown action: %s", a.Action)
	}
}
 */