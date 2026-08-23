package messageattachments

import (
	"context"
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/output"
)

var errDisabled = errors.New("messageattachments: storage disabled")

// NoopService is used when object storage is off.
type NoopService struct{}

func (NoopService) ValidatePending(context.Context, string, string, string, []string) ([]interfaces.ValidatedAttachment, error) {
	return nil, errDisabled
}

func (NoopService) LinkAfterMessage(context.Context, string, string, []interfaces.ValidatedAttachment) error {
	return errDisabled
}

func (NoopService) ReplaceLinked(context.Context, string, string, string, string, []string) error {
	return errDisabled
}

func (NoopService) CreateLinked(ctx context.Context, _ string, _ []interfaces.ValidatedAttachment, create func(context.Context) (string, error)) (string, error) {
	return create(ctx)
}

func (NoopService) ListForMessages(context.Context, []string) (map[string][]thread.MessageAttachment, error) {
	return map[string][]thread.MessageAttachment{}, nil
}

func (NoopService) ApplyToUserMessage(context.Context, *output.LLMMessage, []thread.MessageAttachment, string) error {
	return nil
}

var _ interfaces.MessageAttachmentsService = NoopService{}
