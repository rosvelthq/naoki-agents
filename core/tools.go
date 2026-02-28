package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// ParamSpec describes a single parameter of a tool (for JSON schema / LLM docs).
type ParamSpec struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // "string" | "integer" | "boolean"
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// ToolSpec is the schema for a tool — name, description, parameters.
type ToolSpec struct {
	Name        string      `json:"name"`
	Category    string      `json:"category"`
	Description string      `json:"description"`
	Parameters  []ParamSpec `json:"parameters"`
}

// ToolCall is a single tool invocation from the model (tool name + params).
type ToolCall struct {
	Tool   string                 `json:"tool"`
	Params map[string]interface{} `json:"params"`
}

// ToolResult is the outcome of executing a tool.
type ToolResult struct {
	Tool    string `json:"tool"`
	Success bool   `json:"success"`
	Output  string `json:"output"`
}

// ToolFunc executes a tool with the given params and returns a result.
type ToolFunc func(params map[string]interface{}) ToolResult

// Tool pairs a spec with an executor.
type Tool struct {
	Spec    ToolSpec
	Execute ToolFunc
}

// ToolRegistry is the interface for registering tools (used by adapters/system/tools).
type ToolRegistry interface {
	Register(t Tool)
}

// ParseToolCall extracts a ToolCall from the model's raw text response.
// Handles markdown code blocks (```json ... ```).
func ParseToolCall(raw string) (*ToolCall, error) {
	re := regexp.MustCompile(`(?s)` + "`" + "`" + "`" + `(?:json)?\s*([^` + "`" + `]+)` + "`" + "`" + "`")
	if m := re.FindStringSubmatch(raw); len(m) > 1 {
		raw = strings.TrimSpace(m[1])
	}
	raw = strings.TrimSpace(raw)
	var tc ToolCall
	if err := json.Unmarshal([]byte(raw), &tc); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w — model response was: %.200s", err, raw)
	}
	if tc.Tool == "" {
		return nil, fmt.Errorf("missing \"tool\" key in JSON")
	}
	if tc.Params == nil {
		tc.Params = make(map[string]interface{})
	}
	return &tc, nil
}
