package gemini

// ModelCapabilities describes request shaping for an api-model id.
// Lookups are table-driven — clients must not branch on model id strings.
type ModelCapabilities struct {
	ThinkingLevel string // LOW | MEDIUM | HIGH; empty omits thinkingConfig
}

// CapabilityResolver resolves caps for an api-model id.
type CapabilityResolver interface {
	Resolve(model string) ModelCapabilities
}

// StaticCapabilities is a map-backed resolver (exact api-model keys).
type StaticCapabilities map[string]ModelCapabilities

// Resolve implements CapabilityResolver.
func (s StaticCapabilities) Resolve(model string) ModelCapabilities {
	if s == nil {
		return ModelCapabilities{}
	}
	return s[model]
}

// DefaultCapabilities is Naoki policy for known Gemini api-models.
// gemini-3.8-flash uses thinking HIGH (product decision W3807).
var DefaultCapabilities CapabilityResolver = StaticCapabilities{
	"gemini-3.8-flash": {ThinkingLevel: "HIGH"},
}
