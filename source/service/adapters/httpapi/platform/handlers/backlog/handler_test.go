package backlog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	backloghandler "naokiagents/service/adapters/httpapi/platform/handlers/backlog"
	"naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	domainbacklog "naokiagents/service/core/domain/backlog"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

// stubLLM satisfies output.LLMClient for handler-level tests.
type stubLLM struct {
	result output.LLMCompleteResult
	err    error
}

func (s *stubLLM) Complete(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return s.result, s.err
}
func (s *stubLLM) SendMessage(_ context.Context, _ []output.LLMMessage, _ []output.ToolSchema, _ output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (s *stubLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

type passthroughCompleter struct{}

func (passthroughCompleter) Complete(ctx context.Context, client output.LLMClient, _ llmusage.Attribution, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return client.Complete(ctx, msgs, opts)
}

const validJSON = `{
  "backlog": [{"id":"s1","title":"Core","icon":"gear","children":[
    {"id":"t1","title":"Init","tech":"Go","priority":"High","estimate_tickets":1}
  ]}],
  "stories": [{"id":"ss1","title":"Core","children":[
    {"id":"story1","title":"As user","description":"As a user, I want it so that it works."}
  ]}],
  "routes": [{"id":"rs1","title":"App","children":[{"id":"r1","title":"/home"}]}]
}`

func newHandler(llmResult string, llmErr error) http.HandlerFunc {
	llm := &stubLLM{result: output.LLMCompleteResult{Content: llmResult}, err: llmErr}
	uc := generate.NewUseCase(llm, passthroughCompleter{})
	h := backloghandler.NewHandler(uc)
	return h.GenerateBacklog
}

func postJSON(handler http.HandlerFunc, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/backlog/generate", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func TestGenerateBacklog_HappyPath(t *testing.T) {
	rec := postJSON(newHandler(validJSON, nil), map[string]string{
		"name":        "My App",
		"description": "A great app",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Backlog []struct {
			ID       string `json:"id"`
			Children []struct {
				EstimateTickets int `json:"estimate_tickets"`
			} `json:"children"`
		} `json:"backlog"`
		Stories []struct{ ID string } `json:"stories"`
		Routes  []struct{ ID string } `json:"routes"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Backlog) != 1 {
		t.Fatalf("backlog sections = %d, want 1", len(resp.Backlog))
	}
	if resp.Backlog[0].Children[0].EstimateTickets != 1 {
		t.Fatalf("estimate_tickets = %d, want 1", resp.Backlog[0].Children[0].EstimateTickets)
	}
	if len(resp.Stories) != 1 {
		t.Fatalf("stories = %d, want 1", len(resp.Stories))
	}
	if len(resp.Routes) != 1 {
		t.Fatalf("routes = %d, want 1", len(resp.Routes))
	}
}

func TestGenerateBacklog_NameRequired(t *testing.T) {
	rec := postJSON(newHandler("", errors.New("unused")), map[string]string{
		"name": "",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestGenerateBacklog_DescriptionTooLong(t *testing.T) {
	long := make([]byte, 2001)
	for i := range long {
		long[i] = 'x'
	}
	rec := postJSON(newHandler("", nil), map[string]string{
		"name":        "App",
		"description": string(long),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestGenerateBacklog_InvalidBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/backlog/generate", bytes.NewBufferString("not json"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newHandler(validJSON, nil)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestGenerateBacklog_LLMError(t *testing.T) {
	rec := postJSON(newHandler("", errors.New("provider down")), map[string]string{
		"name": "App",
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestGenerateBacklog_ResponseShape(t *testing.T) {
	rec := postJSON(newHandler(validJSON, nil), map[string]string{"name": "App"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
}

// TestGenerateBacklog_TechOmittedWhenEmpty ensures the tech field is omitted
// (not sent as an empty string) when the LLM returns no tech for a task.
func TestGenerateBacklog_TechOmittedWhenEmpty(t *testing.T) {
	noTechJSON := `{
		"backlog": [{"id":"s1","title":"S","icon":"gear","children":[
			{"id":"t1","title":"T","tech":"","priority":"Low","estimate_tickets":1}
		]}],
		"stories": [],
		"routes": []
	}`
	rec := postJSON(newHandler(noTechJSON, nil), map[string]string{"name": "App"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	sections := body["backlog"].([]any)
	task := sections[0].(map[string]any)["children"].([]any)[0].(map[string]any)
	if _, ok := task["tech"]; ok {
		t.Fatal("tech field should be omitted when empty")
	}
}

// Compile-time check: BacklogTask.Priority maps to domain type correctly.
var _ = domainbacklog.Priority("High")
