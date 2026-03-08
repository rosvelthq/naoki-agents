package ports

import (
	"context"

	"naokiagents/core/domain/tool"
)

type LLMClient interface {
	SendMessage(ctx context.Context, messages []LLMMessage, tools []tool.Tool, opts LLMOptions) (LLMResponse, error)
}
