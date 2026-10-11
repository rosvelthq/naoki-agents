package router

import (
	"fmt"
	"strings"

	platformllm "naokiagents/platform/llm"
)

var knownProviders = map[string]struct{}{
	"anthropic": {},
	"deepseek":  {},
	"gemini":    {},
	"openai":    {},
}

func CanonicalConnectionID(id string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(id), "-", "_"))
}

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

func RouteProviderForModel(model string) (string, error) {
	if provider, ok := StrictProviderForModel(model); ok {
		return provider, nil
	}
	m := strings.ToLower(strings.TrimSpace(model))
	if idx := strings.IndexAny(m, "/:"); idx > 0 {
		return "", fmt.Errorf("%w: unknown model provider", platformllm.ErrUnknownProvider)
	}
	return ProviderForModel(model), nil
}

func APIModelID(model string) string {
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
