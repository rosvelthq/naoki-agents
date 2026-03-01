package tools

import "fmt"

// Param describes a single parameter (for JSON schema / LLM docs).
type Param struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // "string" | "integer" | "boolean"
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// Spec is the schema for a tool — name, description, parameters.
type Spec struct {
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Parameters  []Param `json:"parameters"`
}

// Call is a single invocation from the model (tool name + params).
type Call struct {
	ID     string                 `json:"id,omitempty"`
	Tool   string                 `json:"tool"`
	Params map[string]interface{} `json:"params"`
}

// Result is the outcome of executing a tool.
type Result struct {
	Tool    string `json:"tool"`
	Success bool   `json:"success"`
	Output  string `json:"output"`
}

// Func runs a tool with the given params and returns a result.
type Func func(params map[string]interface{}) Result

// Tool pairs a spec with an executor.
type Tool struct {
	Spec    Spec
	Execute Func
}

// Ok returns a successful Result.
func Ok(tool, format string, a ...interface{}) Result {
	return Result{Tool: tool, Success: true, Output: fmt.Sprintf(format, a...)}
}

// Fail returns a failed Result.
func Fail(tool, format string, a ...interface{}) Result {
	return Result{Tool: tool, Success: false, Output: fmt.Sprintf(format, a...)}
}
