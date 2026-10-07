package interfaces

import (
	"context"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/memory"
)

// AssistantHelpService exposes the public Rosvelt FAQ to a chat turn.
type AssistantHelpService interface {
	Topics(ctx context.Context) ([]memory.NoteRef, error)
	Tools() []agentloopsvc.Tool
}
