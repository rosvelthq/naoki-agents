package chat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	chathandler "naokiagents/service/adapters/httpapi/platform/handlers/chat"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	listexchanges "naokiagents/service/core/application/usecases/chat/resources/exchanges/list"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

type handlerFakeExchangeReader struct {
	exchanges []output.LLMExchange
	limit     int
}

func (f *handlerFakeExchangeReader) ListExchangesByThread(_ context.Context, _, _ string, limit int) ([]output.LLMExchange, error) {
	f.limit = limit
	return f.exchanges, nil
}

func exchangeRequest(uc *listexchanges.UseCase) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/v1/assistant/threads/thread-1/exchanges?limit=1000000", nil)
	req.SetPathValue("id", "thread-1")
	f := testorgscope.New()
	if uc != nil {
		di.AddScoped(f.Builder(), func(di.Resolver) (*listexchanges.UseCase, error) {
			return uc, nil
		})
	}
	ctx := authctx.WithAccount(req.Context(), &auth.Account{ID: "acct-1"})
	ctx = f.BindOrg(ctx, "org-1")
	return req.WithContext(ctx)
}

func TestListExchanges_ReturnsTrace(t *testing.T) {
	reader := &handlerFakeExchangeReader{exchanges: []output.LLMExchange{{
		ThreadID: "thread-1", TurnID: "turn-1", LLMElapsed: 1234 * time.Millisecond,
	}}}
	rec := httptest.NewRecorder()
	chathandler.NewHandler().ListExchanges(rec, exchangeRequest(listexchanges.NewUseCase(reader)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if reader.limit != 1_000_000 {
		t.Fatalf("limit = %d, want 1000000", reader.limit)
	}
	var body struct {
		Exchanges []struct {
			ThreadID     string `json:"threadId"`
			TurnID       string `json:"turnId"`
			LLMElapsedMS int64  `json:"llmElapsedMs"`
		} `json:"exchanges"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Exchanges) != 1 || body.Exchanges[0].ThreadID != "thread-1" ||
		body.Exchanges[0].TurnID != "turn-1" || body.Exchanges[0].LLMElapsedMS != 1234 {
		t.Fatalf("exchanges = %+v", body.Exchanges)
	}
}

func TestListExchanges_TracingDisabled_ReturnsNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	chathandler.NewHandler().ListExchanges(rec, exchangeRequest(nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}
