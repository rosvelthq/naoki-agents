package chat

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listexchanges "naokiagents/service/core/application/usecases/chat/resources/exchanges/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListExchanges(w http.ResponseWriter, r *http.Request) {
	// Reading a trace still requires an authenticated account; the id itself is
	// not part of the query (see the command's doc comment).
	if _, ok := accountIDOrError(w, h, r); !ok {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	// The use case is registered only when the deployment turned tracing on, so
	// an absent one is the gate, not a fault: the route answers 404 exactly as
	// it would for a surface that does not exist in this environment.
	uc, err := di.Get[*listexchanges.UseCase](scope)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	// di.Get, not MustGet: the eight sibling handlers in this package use MustGet
	// and are grandfathered in rulecheck's baseline. The adapter-service-locator
	// rule forbids new ones, so matching their style here would be copying the
	// thing the rule exists to retire.
	org, err := di.Get[input.CurrentOrganization](scope)
	if err != nil {
		writeChatError(w, err)
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	resp, err := uc.Execute(r.Context(), listexchanges.Command{
		OrganizationID: org.ID(),
		ThreadID:       r.PathValue("id"),
		Limit:          limit,
	})
	if err != nil {
		writeChatError(w, err)
		return
	}

	items := make([]exchangeDTO, len(resp.Items))
	for i, exchange := range resp.Items {
		items[i] = exchangeDTO{
			ThreadID:         exchange.ThreadID,
			TurnID:           exchange.TurnID,
			Iteration:        exchange.Iteration,
			RequestedModel:   exchange.RequestedModel,
			ServedModel:      exchange.ServedModel,
			ReasoningLevel:   exchange.ReasoningLevel,
			SystemPrompt:     exchange.SystemPrompt,
			ToolNames:        exchange.ToolNames,
			MessageCount:     exchange.MessageCount,
			RequestBytes:     exchange.RequestBytes,
			Content:          exchange.Content,
			ReasoningContent: exchange.ReasoningContent,
			FinishReason:     exchange.FinishReason,
			ToolCallNames:    exchange.ToolCallNames,
			PromptTokens:     exchange.PromptTokens,
			CompletionTokens: exchange.CompletionTokens,
			TotalTokens:      exchange.TotalTokens,
			LLMElapsedMS:     exchange.LLMElapsedMS,
			Error:            exchange.Error,
			StartedAt:        exchange.StartedAt,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, listExchangesResponse{Exchanges: items})
}
