package chat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"naokiagents/service/core/application/services/sessions/turngate"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	chathandler "naokiagents/service/adapters/httpapi/platform/handlers/chat"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	sendmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/agentruntime"
)

type handlerStubAssistantReads struct{}

func (handlerStubAssistantReads) Tools() []agentloopsvc.Tool { return nil }

func newSendHandler(uc *sendmessage.UseCase) *chathandler.Handler {
	return chathandler.NewHandler()
}

func authRequest(method, path string, body []byte, headers map[string]string, uc *sendmessage.UseCase) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.SetPathValue("id", "conv-1")
	acct := &auth.Account{ID: "acct-1"}
	f := testorgscope.New()
	di.AddScoped(f.Builder(), func(_ di.Resolver) (*sendmessage.UseCase, error) {
		return uc, nil
	})
	ctx := authctx.WithAccount(req.Context(), acct)
	ctx = f.BindOrg(ctx, "org-1")
	req = req.WithContext(ctx)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return req
}

func TestSendMessage_MissingAccept_Returns400(t *testing.T) {
	repo := &handlerFakeChatRepo{
		conv:        chat.Conversation{ID: "conv-1", OrganizationID: "org-1", CreatedBy: "acct-1"},
		leaseResult: chat.LeaseAcquired,
	}
	uc := sendmessage.NewUseCase(repo, &testutil.MockConversationHistory{}, handlerFakeLoop{}, handlerFakeLLM{}, handlerStubAssistantReads{}, nil, nil, nil, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4-flash",
		LeaseTimeout: 10 * time.Minute,
		MaxMessages:  50,
	})
	h := newSendHandler(uc)

	body, _ := json.Marshal(map[string]string{"content": "hi"})
	req := authRequest(http.MethodPost, "/v1/chat/conversations/conv-1/messages", body, map[string]string{
		"Content-Type": "application/json",
	}, uc)
	rec := httptest.NewRecorder()
	h.SendMessage(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
}

func TestSendMessage_HappyPath_StreamsSSE(t *testing.T) {
	repo := &handlerFakeChatRepo{
		conv:        chat.Conversation{ID: "conv-1", OrganizationID: "org-1", CreatedBy: "acct-1"},
		leaseResult: chat.LeaseAcquired,
	}
	uc := sendmessage.NewUseCase(repo, &testutil.MockConversationHistory{}, handlerFakeLoop{}, handlerFakeLLM{}, handlerStubAssistantReads{}, nil, nil, nil, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4-flash",
		LeaseTimeout: 10 * time.Minute,
		MaxMessages:  50,
	})
	h := newSendHandler(uc)

	body, _ := json.Marshal(map[string]string{"content": "hi"})
	req := authRequest(http.MethodPost, "/v1/chat/conversations/conv-1/messages", body, map[string]string{
		"Content-Type": "application/json",
		"Accept":       "text/event-stream",
	}, uc)
	rec := httptest.NewRecorder()
	h.SendMessage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	if !strings.Contains(rec.Body.String(), "event: done") {
		t.Fatalf("body = %q, want done SSE frame", rec.Body.String())
	}
}

func TestSendMessage_ArchivedPreflight_Returns404(t *testing.T) {
	now := time.Now()
	repo := &handlerFakeChatRepo{
		conv: chat.Conversation{
			ID:             "conv-1",
			OrganizationID: "org-1",
			CreatedBy:      "acct-1",
			ArchivedAt:     &now,
		},
		leaseResult: chat.LeaseAcquired,
	}
	uc := sendmessage.NewUseCase(repo, &testutil.MockConversationHistory{}, handlerFakeLoop{}, handlerFakeLLM{}, handlerStubAssistantReads{}, nil, nil, nil, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4-flash",
		LeaseTimeout: 10 * time.Minute,
		MaxMessages:  50,
	})
	h := newSendHandler(uc)

	body, _ := json.Marshal(map[string]string{"content": "hi"})
	req := authRequest(http.MethodPost, "/v1/chat/conversations/conv-1/messages", body, map[string]string{
		"Content-Type": "application/json",
		"Accept":       "text/event-stream",
	}, uc)
	rec := httptest.NewRecorder()
	h.SendMessage(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body: %s", rec.Code, rec.Body.String())
	}
}

type handlerFakeChatRepo struct {
	conv        chat.Conversation
	getErr      error
	leaseResult chat.LeaseAcquireResult
}

func (f *handlerFakeChatRepo) CreateConversationWithOwner(context.Context, chat.Conversation, string) (chat.Conversation, error) {
	return chat.Conversation{}, nil
}
func (f *handlerFakeChatRepo) GetConversation(context.Context, string) (chat.Conversation, error) {
	if f.getErr != nil {
		return chat.Conversation{}, f.getErr
	}
	return f.conv, nil
}
func (f *handlerFakeChatRepo) ListConversations(context.Context, string, bool) ([]chat.Conversation, error) {
	return nil, nil
}
func (f *handlerFakeChatRepo) UpdateConversation(context.Context, chat.Conversation) error {
	return nil
}
func (f *handlerFakeChatRepo) AppendMessage(context.Context, chat.Message) (chat.Message, error) {
	return chat.Message{}, nil
}
func (f *handlerFakeChatRepo) ListMessages(context.Context, string, int64, int) ([]chat.Message, error) {
	return nil, nil
}
func (f *handlerFakeChatRepo) GetMessage(context.Context, string, string) (chat.Message, error) {
	return chat.Message{}, nil
}
func (f *handlerFakeChatRepo) AcquireSendLease(context.Context, string, string, string, time.Duration) (chat.LeaseAcquireResult, error) {
	return f.leaseResult, nil
}
func (f *handlerFakeChatRepo) ReleaseSendLease(context.Context, string, string, bool) error {
	return nil
}

type handlerFakeLoop struct{}

func (handlerFakeLoop) Run(context.Context, agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	return agentloopsvc.RunResult{Result: agentruntime.Result{StopReason: agentloopsvc.StopDone}}, nil
}

type handlerFakeLLM struct{}

func (handlerFakeLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (handlerFakeLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{FinishReason: output.FinishStop}, nil
}
func (handlerFakeLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
func (handlerFakeLLM) PreflightModel(string) error           { return nil }
