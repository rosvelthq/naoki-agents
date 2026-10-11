//go:build integration

package llmexchangetrace

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	llmexchangerepo "naokiagents/service/adapters/repositories/llmexchangerepository/postgresql"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

type exchangeDTO struct {
	ThreadID         string   `json:"threadId"`
	TurnID           string   `json:"turnId"`
	Iteration        int      `json:"iteration"`
	RequestedModel   string   `json:"requestedModel"`
	ServedModel      string   `json:"servedModel"`
	SystemPrompt     string   `json:"systemPrompt"`
	Content          string   `json:"content"`
	ReasoningContent string   `json:"reasoningContent"`
	ToolNames        []string `json:"toolNames"`
	TotalTokens      int      `json:"totalTokens"`
	LLMElapsedMS     int64    `json:"llmElapsedMs"`
	Error            string   `json:"error"`
}

type listExchangesResponse struct {
	Exchanges []exchangeDTO `json:"exchanges"`
}

// The route, the permission, the DI registration and the handler are four
// separate pieces, each with its own passing tests, and the request only works
// if all four agree. Nothing short of a real request over the real mux proves
// that, which is why a feature can be fully unit-tested and still answer 404.
func TestE2E_ExchangeEndpoint_ServesAThreadsTraceToAnAdmin(t *testing.T) {
	deps := integration.Dependencies(t)
	if deps.Infra.LLMExchangeReader == nil {
		t.Fatal("tracing is off in a suite whose TestMain turns it on; the gate is wired wrong")
	}

	srv := newServer(t)
	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("exchange-endpoint-%d", time.Now().UnixNano()))
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())
	t.Cleanup(func() { deleteThreadRows(t, orgID, threadID) })

	// Seeded through the real store rather than by running a turn: this test is
	// about the read path, and a provider call would make it slow and flaky for
	// no added coverage (the real-turn path has its own test).
	store := llmexchangerepo.NewRepository(postgresql.New(deps.DB), 72*time.Hour)
	seeded := sampleExchange(orgID, threadID, 1, time.Now().UTC())
	if err := store.RecordExchange(context.Background(), seeded); err != nil {
		t.Fatalf("seed exchange: %v", err)
	}

	res := httpclient.JSONRequest(t, http.MethodGet,
		srv.URL+"/v1/assistant/threads/"+threadID+"/exchanges", nil, sess.AccessToken, orgID)
	body := httpclient.ReadBody(t, res)
	if res.StatusCode == http.StatusNotFound {
		t.Fatalf("the route answered 404 with tracing on: either it is not registered or the use case is not in the DI scope; body: %s", body)
	}
	if res.StatusCode == http.StatusForbidden {
		t.Fatalf("the signup admin was denied llm_trace:read; the permission migration has not been applied to this database; body: %s", body)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list exchanges: %d %s", res.StatusCode, body)
	}

	got := httpclient.DecodeJSON[listExchangesResponse](t, body)
	if len(got.Exchanges) != 1 {
		t.Fatalf("exchanges = %d, want 1; body: %s", len(got.Exchanges), body)
	}
	ex := got.Exchanges[0]
	if ex.SystemPrompt != seeded.SystemPrompt {
		t.Errorf("systemPrompt = %q, want %q", ex.SystemPrompt, seeded.SystemPrompt)
	}
	if ex.Content != seeded.Content || ex.ReasoningContent != seeded.ReasoningContent {
		t.Errorf("the answer did not survive the wire: %+v", ex)
	}
	if len(ex.ToolNames) != len(seeded.ToolNames) {
		t.Errorf("toolNames = %v, want %v", ex.ToolNames, seeded.ToolNames)
	}
	// The wire carries milliseconds, not a Go duration serialized as nanoseconds.
	if ex.LLMElapsedMS != seeded.LLMElapsed.Milliseconds() {
		t.Errorf("llmElapsedMs = %d, want %d", ex.LLMElapsedMS, seeded.LLMElapsed.Milliseconds())
	}
	if ex.ServedModel != seeded.ServedModel || ex.TurnID != seeded.TurnID {
		t.Errorf("identity fields did not survive: %+v", ex)
	}
}

// A member can hold a conversation; that must not let them read the prompt the
// agent ran under. The permission is the only thing standing between the two,
// so it gets a test of its own.
func TestE2E_ExchangeEndpoint_DeniesAMemberWithoutTheTracePermission(t *testing.T) {
	deps := integration.Dependencies(t)
	srv := newServer(t)

	_, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("exchange-owner-%d", time.Now().UnixNano()))
	member, _ := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("exchange-member-%d", time.Now().UnixNano()))
	integration.AddOrgMemberWithRole(t, deps.DB, orgID, member.UserID, "member")

	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())
	res := httpclient.JSONRequest(t, http.MethodGet,
		srv.URL+"/v1/assistant/threads/"+threadID+"/exchanges", nil, member.AccessToken, orgID)
	body := httpclient.ReadBody(t, res)

	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("a plain member got %d reading a trace, want 403; body: %s", res.StatusCode, body)
	}
}
