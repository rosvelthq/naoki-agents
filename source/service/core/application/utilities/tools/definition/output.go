package definition

import (
	"encoding/json"

	"naokiagents/service/core/ports/output"
)

// ToOutput converts a validated tool definition into the LLM port schema.
func ToOutput(d ToolDefinition) (output.ToolSchema, error) {
	if err := d.Validate(); err != nil {
		return output.ToolSchema{}, err
	}
	raw, err := json.Marshal(d.Parameters)
	if err != nil {
		return output.ToolSchema{}, err
	}
	return output.ToolSchema{
		Name:        d.Name,
		Description: d.Description,
		Schema:      raw,
	}, nil
}

// MustOutput is like ToOutput but panics on validation or marshal errors.
func MustOutput(d ToolDefinition) output.ToolSchema {
	s, err := ToOutput(d)
	if err != nil {
		panic(err)
	}
	return s
}
