//go:build integration

package llmexchangetrace

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// This is the only test that proves the feature rather than its parts: a real
// chat turn, through the real HTTP endpoint, against a real provider, leaving a
// real trace row. Everything else in this suite and in the unit batteries can
// pass while the composition root forgets to wire the decorator — which is
// exactly the class of bug this catches.
//
// It calls a paid provider and inherits its latency (gemini-3.8-flash has been
// measured anywhere from 2s to 180s on the global endpoint), so it is opt-in:
// NAOKI_E2E_REAL_LLM=1. Unguarded it would make the suite both expensive and
// flaky, and a flaky e2e gets disabled, which is how a feature ends up with no
// end-to-end coverage at all.
func TestE2E_ExchangeTrace_ARealChatTurnLeavesATrace(t *testing.T) {
	if os.Getenv("NAOKI_E2E_REAL_LLM") != "1" {
		t.Skip("set NAOKI_E2E_REAL_LLM=1 to run the real-provider trace path")
	}
	deps := integration.Dependencies(t)
	if deps.Infra.LLMExchangeTracer == nil {
		t.Fatal("tracing is off in a suite whose TestMain turns it on; the gate is wired wrong")
	}

	srv := newServer(t)
	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("exchange-chat-%d", time.Now().UnixNano()))

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/assistant/threads",
		strings.NewReader(`{}`), sess.AccessToken, orgID)
	body := httpclient.ReadBody(t, res)
	if res.StatusCode == http.StatusNotFound {
		t.Skip("assistant chat routes are not registered in this environment")
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create thread: %d %s", res.StatusCode, body)
	}
	threadID := httpclient.DecodeJSON[struct {
		ID string `json:"id"`
	}](t, body).ID
	if threadID == "" {
		t.Fatal("create thread response carried no id")
	}
	t.Cleanup(func() { deleteThreadRows(t, orgID, threadID) })

	sendAndDrain(t, srv.URL+"/v1/assistant/threads/"+threadID+"/messages",
		`{"content":"responde solamente con la palabra listo"}`, sess.AccessToken, orgID)

	if n := countThreadRows(t, orgID, threadID); n == 0 {
		t.Fatal("a real chat turn completed and left no exchange trace")
	}

	exchanges, err := deps.Infra.LLMExchangeReader.ListExchangesByThread(context.Background(), orgID, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(exchanges) == 0 {
		t.Fatal("rows exist but the reader returns none; the read path disagrees with the write path")
	}

	ex := exchanges[0]
	// The system prompt is assembled at runtime and appears nowhere in the
	// thread. If the trace has it, the trace is answering the question it exists
	// for; if it does not, the row is bookkeeping.
	if strings.TrimSpace(ex.SystemPrompt) == "" {
		t.Error("the trace carries no system prompt, which is the one field the thread cannot show")
	}
	if ex.ServedModel == "" {
		t.Error("the trace does not say which model answered")
	}
	if ex.LLMElapsed <= 0 {
		t.Error("the trace does not say how long the provider took")
	}
	if ex.TurnID == "" {
		t.Error("the trace has no correlation id, so its iterations cannot be grouped")
	}
	if ex.Content == "" && ex.Error == "" && len(ex.ToolCallNames) == 0 {
		t.Errorf("the trace records neither an answer, a tool call nor a failure: %+v", ex)
	}
	t.Logf("traced %d exchange(s): model=%s elapsed=%s tokens=%d prompt_bytes=%d tools=%d",
		len(exchanges), ex.ServedModel, ex.LLMElapsed, ex.TotalTokens, ex.RequestBytes, len(ex.ToolNames))
}

// sendAndDrain posts an SSE turn and reads it to completion, so the assertions
// below run after the loop finished rather than racing it.
func sendAndDrain(t *testing.T, url, payload, token, orgID string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Organization-Id", orgID)

	client := &http.Client{Timeout: 5 * time.Minute}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("send message: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		t.Skip("assistant chat routes are not registered in this environment")
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("send message: %d", res.StatusCode)
	}

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var lastEvent string
	for scanner.Scan() {
		line := scanner.Text()
		if name, ok := strings.CutPrefix(line, "event: "); ok {
			lastEvent = strings.TrimSpace(name)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read stream: %v", err)
	}
	t.Logf("stream closed on event %q", lastEvent)
}
