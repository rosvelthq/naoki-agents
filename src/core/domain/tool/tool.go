package tool

import "encoding/json"

type Tool struct {
	Name        string
	Description string
	Parameters  ParameterSchema
	ReadOnly    bool // true = safe for read-only phases
}

// ParameterSchema wraps a JSON Schema definition for tool parameters.
type ParameterSchema struct {
	raw json.RawMessage
}

func NewParameterSchema(schema json.RawMessage) ParameterSchema {
	return ParameterSchema{raw: schema}
}

func (p ParameterSchema) Raw() json.RawMessage {
	return p.raw
}

func (p ParameterSchema) MarshalJSON() ([]byte, error) {
	if p.raw == nil {
		return []byte("{}"), nil
	}
	return p.raw, nil
}

func (p *ParameterSchema) UnmarshalJSON(data []byte) error {
	p.raw = make(json.RawMessage, len(data))
	copy(p.raw, data)
	return nil
}
