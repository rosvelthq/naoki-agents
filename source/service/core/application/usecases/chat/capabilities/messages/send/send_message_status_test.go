package send_test

import (
	"context"
	"strings"
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/output"
)

type statusStub struct{ account, org string }

func (s *statusStub) Tools(accountID, organizationID string) []agentloopsvc.Tool {
	s.account, s.org = accountID, organizationID
	return []agentloopsvc.Tool{namedStatusTool{}}
}

type namedStatusTool struct{}

func (namedStatusTool) Schema() output.ToolSchema { return output.ToolSchema{Name: "naoki_status"} }
func (namedStatusTool) Execute(context.Context, output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return agentloopsvc.ToolOutput{}, nil
}
func (namedStatusTool) ToHumanString(output.LLMToolCall) string { return "naoki_status" }

func TestSendWithStatusAddsTheToolAndTheRule(t *testing.T) {
	loop := &promptAndToolsLoop{}
	status := &statusStub{}
	conv := goodConv()
	conv.OrganizationID = "org-1"
	uc := newUC(&fakeChatRepo{conv: conv, leaseResult: chat.LeaseAcquired}, loop, nil).WithStatus(status)
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	if !has(loop.tools, "naoki_status") {
		t.Fatalf("tools = %v", loop.tools)
	}
	if !strings.Contains(loop.system, "answered with naoki_status") || !strings.Contains(loop.system, "Do not list everything you read") {
		t.Fatalf("status rule missing:\n%s", loop.system)
	}
	if status.account != baseCmd().AccountID || status.org != conv.OrganizationID {
		t.Fatalf("tool bound to %s/%s, want the sender and the conversation's organization", status.account, status.org)
	}
}

func TestSendWithoutStatusHasNeitherToolNorRule(t *testing.T) {
	loop := runAssistantTurn(t, nil, nil)
	if has(loop.tools, "naoki_status") || strings.Contains(loop.system, "naoki_status") {
		t.Fatal("status leaked without being wired")
	}
}
