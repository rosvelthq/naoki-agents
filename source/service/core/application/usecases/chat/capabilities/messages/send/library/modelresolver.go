package library

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/chat"
)

func ResolveModel(requested, defaultModel string) (string, error) {
	model := strings.TrimSpace(requested)
	if model == "" {
		model = strings.TrimSpace(defaultModel)
	}
	if model == "" {
		return "", fmt.Errorf("%w: model required", chat.ErrInvalid)
	}
	if !strings.Contains(model, "/") && !strings.Contains(model, ":") {
		return "", fmt.Errorf("%w: model provider prefix required", chat.ErrInvalid)
	}
	return model, nil
}
