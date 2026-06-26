package send

import (
	"errors"
	"fmt"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/output"
)

func mapLLMRoutingErr(err error) error {
	switch {
	case errors.Is(err, output.ErrLLMUnknownProvider):
		return fmt.Errorf("%w: %w", chat.ErrInvalid, err)
	case errors.Is(err, output.ErrLLMProviderNotConfigured):
		return fmt.Errorf("%w: %w", chat.ErrProviderUnavailable, err)
	default:
		return err
	}
}
