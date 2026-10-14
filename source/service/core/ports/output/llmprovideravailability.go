package output

// LLMProviderAvailability reports whether this service instance has a
// platform credential for a provider or connection.
type LLMProviderAvailability interface {
	ProviderConfigured(provider string) bool
}
