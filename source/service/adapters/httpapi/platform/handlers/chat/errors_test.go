package chat

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/core/domain/llmspendlimit"
)

// A chat turn refused by the organization's monthly LLM limit is a 402 the
// app can explain, not a 500.
func TestWriteChatErrorMonthlyLimitIs402(t *testing.T) {
	rec := httptest.NewRecorder()
	writeChatError(rec, fmt.Errorf("send: %w", &llmspendlimit.ErrMonthlyLimitReached{Dimension: "tokens", Limit: 1, Current: 5}))
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("status = %d, want 402", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "llm_monthly_limit_reached") {
		t.Errorf("body = %s", rec.Body.String())
	}
}
