package gemini

import "strings"

// ModelCapabilities describes request shaping for an api-model id.
// Lookups are table-driven — clients must not branch on model id strings.
type ModelCapabilities struct {
	ThinkingLevel string // LOW | MEDIUM | HIGH; empty omits thinkingConfig
	// Levels are the ones this model actually accepts. Empty means unknown, in
	// which case a per-call override is taken on trust; a populated list makes
	// an unsupported override fall back to ThinkingLevel instead of sending a
	// value the provider will reject.
	Levels []string
}

// resolveThinkingLevel picks the level for one call: an override the model
// admits wins, anything else keeps the model default. Fail-soft on purpose —
// a bad dial should cost a default, never a failed request.
func (m ModelCapabilities) resolveThinkingLevel(override string) string {
	override = strings.ToUpper(strings.TrimSpace(override))
	if override == "" {
		return m.ThinkingLevel
	}
	if len(m.Levels) == 0 {
		return override
	}
	for _, l := range m.Levels {
		if strings.EqualFold(strings.TrimSpace(l), override) {
			return override
		}
	}
	return m.ThinkingLevel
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
