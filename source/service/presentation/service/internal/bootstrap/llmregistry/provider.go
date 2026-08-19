package llmregistry

import "strings"

var knownProviders = map[string]struct{}{
	"anthropic": {},
	"deepseek":  {},
	"gemini":    {},
	"openai":    {},
}

// ProviderForModel maps a model id to its LLM adapter name.
// Model ids are unique per vendor (gpt-* → openai, claude-* → anthropic, …).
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
	m := strings.ToLower(strings.TrimSpace(model))
	idx := strings.IndexAny(m, "/:")
	if idx <= 0 {
		return "", false
	}
	provider := strings.TrimSpace(m[:idx])
	_, ok := knownProviders[provider]
	if !ok {
		return "", false
	}
	return provider, ok
}

// APIModelID strips a strict provider prefix (deepseek/, openai:, …) and an
// optional catalog release suffix (…/0813) for adapter calls.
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
