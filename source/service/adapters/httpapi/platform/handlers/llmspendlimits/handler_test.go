package llmspendlimits

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPut_RefusesOutOfRangeLimitsWithAReadableMessage(t *testing.T) {
	cases := map[string]string{
		"token limit beyond 64 bits": `{"monthly_token_limit":100000000000000000000}`,
		"fractional token limit":     `{"monthly_token_limit":1.5}`,
		"credit limit too large":     `{"monthly_credit_limit":10000000000000}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			(&Handler{}).Put(rec, httptest.NewRequest(http.MethodPut, "/v1/llm-spend-limits", strings.NewReader(body)))
			if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "Go") || !strings.Contains(rec.Body.String(), "monthly_") {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}
