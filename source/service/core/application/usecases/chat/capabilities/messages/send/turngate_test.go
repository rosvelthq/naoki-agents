package send_test

import (
	"context"
	"testing"
	"time"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/sessions/turngate"
	sendmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
	"naokiagents/service/core/domain/chat"
	"naokiagents/services/agentruntime"
)

// blockingLoop stands for a long LLM call: it runs until its context ends.
type blockingLoop struct {
	started chan struct{}
	runCtx  context.Context
}

func (b *blockingLoop) Run(ctx context.Context, _ agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	b.runCtx = ctx
	close(b.started)
	<-ctx.Done()
	return agentloopsvc.RunResult{Result: agentruntime.Result{StopReason: agentloopsvc.StopCancelled}}, nil
}

// Stop on the replica running an assistant turn must cut it at once, even
// mid-call. The gate was never wired in production (stage, 2026-10-05: Stop
// let a whole essay finish).
func TestSend_TurnGateInterruptCancelsTheRunningTurn(t *testing.T) {
	gate := turngate.NewService()
	loop := &blockingLoop{started: make(chan struct{})}
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	uc := sendmessage.NewUseCase(repo, fakeConversationHistory{}, loop, fakeLLM{}, stubAssistantReads{}, nil, nil, nil, nil, gate,
		sendmessage.Options{DefaultModel: "deepseek/deepseek-v4-flash", LeaseTimeout: 10 * time.Minute, MaxMessages: 50})

	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	done := make(chan []sendlib.StreamEvent, 1)
	go func() { done <- drainEvents(resp) }()

	select {
	case <-loop.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the turn never started")
	}
	if !gate.Interrupt(baseCmd().ConversationID) {
		t.Fatal("the running turn is not registered with the gate")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the turn kept running after the interrupt")
	}
	if loop.runCtx.Err() == nil {
		t.Fatal("the loop's context was not cancelled")
	}
}
