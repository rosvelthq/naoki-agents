package threadturn

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/domain/llmspendlimit"
	"naokiagents/services/conversations"
)

// ContextTooLongNotice is shown when a turn still exceeds the model's window
// after compaction. Callers match output.ErrLLMContextTooLong themselves: a
// library may not import the output port.
const ContextTooLongNotice = "This conversation is too long for the model's context window. Start a new conversation or shorten the history and try again."

// ProviderNotConfiguredNotice is shown when the selected model has neither a
// platform key nor a usable organization key. Callers match
// output.ErrLLMProviderNotConfigured themselves: this library cannot import
// the output port.
const ProviderNotConfiguredNotice = "The model for this conversation has no key on this workspace. An admin can add one in Settings → LLM keys or choose another default in Settings → Models."

// FailureNotice is what the user reads when a turn fails for a reason they
// can fix; empty when the failure is ours to fix. Turns that used to end as a
// bare "failed" left an organization guessing why its own key stopped working.
func FailureNotice(err error) string {
	if errors.Is(err, appvars.ErrModelNotPriced) {
		return "This model has no active pricing in the catalog, so the request was not sent. Choose another model or ask an admin to update the catalog."
	}
	var monthly *llmspendlimit.ErrMonthlyLimitReached
	if errors.As(err, &monthly) {
		return fmt.Sprintf("This organization reached its monthly AI limit (%s). An admin can raise it in Settings → Models.", monthly.Dimension)
	}
	var byok *llmcredential.RejectedError
	if errors.As(err, &byok) {
		return fmt.Sprintf("Your organization's %s key %q was rejected by the provider. Update or remove it in Settings → LLM keys.", providerName(byok.Provider), byok.Label)
	}
	return ""
}

// Notice records text as a system notice inside the turn, before it ends.
func Notice(ctx context.Context, history interfaces.ConversationHistory, orgID, threadID string, marker Marker, text string) (conversations.Message, error) {
	payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventNotice, Text: text}, nil)
	if err != nil {
		return conversations.Message{}, err
	}
	turnID := marker.ID
	rows, err := history.Append(ctx, conversations.Append{
		OrganizationID: orgID,
		ThreadID:       threadID,
		Messages:       []conversations.NewMessage{{Type: conversations.TypeEvent, TurnID: &turnID, Payload: payload}},
	})
	if err != nil {
		return conversations.Message{}, fmt.Errorf("persist turn notice: %w", err)
	}
	if len(rows) != 1 {
		return conversations.Message{}, fmt.Errorf("persist turn notice: append returned %d rows", len(rows))
	}
	return rows[0], nil
}

func providerName(p string) string {
	switch p {
	case "openai":
		return "OpenAI"
	case "anthropic":
		return "Anthropic"
	case "gemini":
		return "Gemini"
	default:
		return p
	}
}
