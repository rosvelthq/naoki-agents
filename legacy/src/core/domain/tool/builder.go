package tool

import "encoding/json"

// RegistryBuilder provides fluent construction of a tool registry.
type RegistryBuilder struct {
	registry *Registry
	err      error
}

func NewRegistryBuilder() *RegistryBuilder {
	return &RegistryBuilder{
		registry: NewRegistry(),
	}
}

func (b *RegistryBuilder) Add(name, description string, schema json.RawMessage) *RegistryBuilder {
	if b.err != nil {
		return b
	}
	b.err = b.registry.Register(Tool{
		Name:        name,
		Description: description,
		Parameters:  NewParameterSchema(schema),
	})
	return b
}

func (b *RegistryBuilder) AddTool(t Tool) *RegistryBuilder {
	if b.err != nil {
		return b
	}
	b.err = b.registry.Register(t)
	return b
}

func (b *RegistryBuilder) Build() (*Registry, error) {
	if b.err != nil {
		return nil, b.err
	}
	return b.registry, nil
}
