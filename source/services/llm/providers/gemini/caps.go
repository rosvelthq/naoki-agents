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

// FuncCapabilities adapts a function to CapabilityResolver.
type FuncCapabilities func(model string) ModelCapabilities

// Resolve implements CapabilityResolver.
func (f FuncCapabilities) Resolve(model string) ModelCapabilities {
	if f == nil {
		return ModelCapabilities{}
	}
	return f(model)
}

// DefaultCapabilities is the offline fallback when the catalog has no row.
// Prefer apv_llm_models.capabilities via the pricing catalog at wire time.
// gemini-3.8-flash default MEDIUM (W3807 Phase 2).
var DefaultCapabilities CapabilityResolver = StaticCapabilities{
	"gemini-3.8-flash": {ThinkingLevel: "MEDIUM"},
}
