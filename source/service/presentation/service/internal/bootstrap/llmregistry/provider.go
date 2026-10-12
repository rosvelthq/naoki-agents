package llmregistry

import (
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

var knownProviders = map[string]struct{}{
	"anthropic": {},
	"deepseek":  {},
	"gemini":    {},
	"openai":    {},
	"custom":    {},
}

// CanonicalConnectionID normalizes connection ids to UPPER with hyphens as
// underscores (A1), matching appvars.CanonicalKey segment rules so
// vertex-us-east1 and VERTEX-US_EAST1 resolve to the same client.
func CanonicalConnectionID(id string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(id), "-", "_"))
}

// ProviderForModel maps a bare model id to its legacy LLM adapter name.
// Prefixed refs should use RouteProviderForModel / StrictProviderForModel.
func ProviderForModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return "deepseek"
	}
	switch {
	case strings.HasPrefix(m, "claude"):
		return "anthropic"
	case strings.HasPrefix(m, "gpt-"), strings.HasPrefix(m, "o1-"), strings.HasPrefix(m, "o3-"),
		strings.HasPrefix(m, "o1"), strings.HasPrefix(m, "o3"), strings.HasPrefix(m, "chatgpt"):
		return "openai"
	case strings.HasPrefix(m, "gemini"):
		return "gemini"
	case strings.HasPrefix(m, "deepseek"):
		return "deepseek"
	default:
		return "deepseek"
	}
}

// StrictProviderForModel parses {connection}/{api-model} (or provider:model).
// Legacy vendors stay lowercase; other connection ids canonicalize to UPPER.
func StrictProviderForModel(model string) (string, bool) {
	m := strings.TrimSpace(model)
	idx := strings.IndexAny(m, "/:")
	if idx <= 0 {
		return "", false
	}
	prefix := strings.TrimSpace(m[:idx])
	if prefix == "" {
		return "", false
	}
	lower := strings.ToLower(prefix)
	if _, ok := knownProviders[lower]; ok {
		return lower, true
	}
	if !connectionIDOK(prefix) {
		return "", false
	}
	return CanonicalConnectionID(prefix), true
}

func connectionIDOK(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

// RouteProviderForModel resolves the connection/provider for a model id.
// Prefixed ids stay strict; bare job env ids fall back to the vendor heuristic.
func RouteProviderForModel(model string) (string, error) {
	if provider, ok := StrictProviderForModel(model); ok {
		return provider, nil
	}
	m := strings.ToLower(strings.TrimSpace(model))
	if idx := strings.IndexAny(m, "/:"); idx > 0 {
		return "", fmt.Errorf("%w: unknown model provider", output.ErrLLMUnknownProvider)
	}
	return ProviderForModel(model), nil
}

// APIModelID strips a strict connection/provider prefix and an optional
// catalog release suffix (…/0813) for adapter calls.
func APIModelID(model string) string {
	m := strings.TrimSpace(model)
	if len(m) > len("custom/") && strings.EqualFold(m[:len("custom/")], "custom/") {
		return m[len("custom/"):]
	}
	parts := strictModelParts(model)
	if len(parts) < 2 {
		return strings.TrimSpace(model)
	}
	return parts[1]
}

func strictModelParts(model string) []string {
	m := strings.TrimSpace(model)
	if m == "" {
		return nil
	}
	parts := strings.FieldsFunc(m, func(r rune) bool { return r == '/' || r == ':' })
	out := parts[:0]
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func hasStrictPrefix(model string) bool {
	_, ok := StrictProviderForModel(model)
	return ok
}
