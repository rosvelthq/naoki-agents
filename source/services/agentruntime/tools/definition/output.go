package definition

import (
	"encoding/json"

	"naokiagents/platform/llm"
)

// ToOutput converts a validated tool definition into the LLM port schema.
func ToOutput(d ToolDefinition) (llm.ToolSchema, error) {
	if err := d.Validate(); err != nil {
		return llm.ToolSchema{}, err
	}
	raw, err := json.Marshal(d.Parameters)
	if err != nil {
		return llm.ToolSchema{}, err
	}
	return llm.ToolSchema{
		Name:        d.Name,
		Description: d.Description,
		Schema:      raw,
	}, nil
}

// MustOutput is like ToOutput but panics on validation or marshal errors.
func MustOutput(d ToolDefinition) llm.ToolSchema {
	s, err := ToOutput(d)
	if err != nil {
		panic(err)
	}
	return s
}
