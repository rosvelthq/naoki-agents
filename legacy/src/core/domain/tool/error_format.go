package tool

import "fmt"

// FormatError produces a uniform error block for tool results.
func FormatError(toolName string, err error) string {
	msg := TruncateError(err.Error())
	return fmt.Sprintf("[tool-error] %s: %s", toolName, msg)
}
