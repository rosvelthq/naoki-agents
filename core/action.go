package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Deprecated: Use ToolCall, ToolResult, and ParseToolCall in core/tools.go with
// adapters/system.Registry instead. Action-based dispatch is replaced by the tool registry.

// Action represents a single tool call from the model.
type Action struct {
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	Content string `json:"content,omitempty"`
	Command string `json:"command,omitempty"`
	Done    bool   `json:"done,omitempty"`
}

// ParseAction extracts a single JSON action from the model response (handles markdown code blocks).
func ParseAction(response string) (*Action, error) {
	re := regexp.MustCompile("(?s)```(?:json)?\\s*([^`]+)```")
	if m := re.FindStringSubmatch(response); len(m) > 1 {
		response = strings.TrimSpace(m[1])
	}
	response = strings.TrimSpace(response)
	var a Action
	if err := json.Unmarshal([]byte(response), &a); err != nil {
		return nil, err
	}
	return &a, nil
}
