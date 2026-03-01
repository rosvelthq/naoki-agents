package tools

// RegistryBuilder builds a composite Provider from multiple adapters.
type RegistryBuilder struct {
	providers []Provider
}

// NewRegistryBuilder returns a builder for a composite registry.
func NewRegistryBuilder() *RegistryBuilder {
	return &RegistryBuilder{}
}

// AddProvider adds a Provider (e.g. system adapter or a future one).
func (b *RegistryBuilder) AddProvider(p Provider) *RegistryBuilder {
	if p != nil {
		b.providers = append(b.providers, p)
	}
	return b
}

// Build returns a Registry that implements Provider.
func (b *RegistryBuilder) Build() *Registry {
	return &Registry{providers: b.providers}
}
