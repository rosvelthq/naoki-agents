package answer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/askuser"
	"naokiagents/service/core/application/library/pendingask"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	content := strings.TrimSpace(cmd.Content)
	if content == "" {
		return Response{}, fmt.Errorf("%w: answer content required", ticket.ErrInvalidSession)
	}
	requested, err := u.policyModel(ctx, cmd.Model)
	if err != nil {
		return Response{}, err
	}
	model, err := sessionlib.ResolveModel(requested, u.defaultModel)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %v", ticket.ErrInvalidSession, err)
	}
	// Pricing refusals are surfaced inside the turn by the runner's failure notice.
	// The strict client checks again before sending anything to the provider.
	if err := u.llm.PreflightModel(ctx, model); err != nil && !errors.Is(err, appvars.ErrModelNotPriced) {
		return Response{}, fmt.Errorf("%w: %v", ticket.ErrInvalidSession, err)
	}

	tk, state, err := u.runtime.LoadSession(ctx, cmd.AccountID, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}

	rows, err := u.runtime.Conversations.Tail(ctx, conversations.Tail{
		OrganizationID: tk.OrganizationID, ThreadID: *state.ChatThreadID, MaxRows: u.maxMessages,
	})
	if err != nil {
		return Response{}, fmt.Errorf("list messages: %w", err)
	}
	pending, ok := pendingask.Find(rows, conversations.ThreadChat)
	if !ok {
		return Response{}, ticket.ErrNoPendingAskUser
	}
	if wantMessageID := strings.TrimSpace(cmd.MessageID); wantMessageID != "" && wantMessageID != pending.MessageID {
		return Response{}, fmt.Errorf("%w: message id does not match pending ask", ticket.ErrNoPendingAskUser)
	}
	wantID := strings.TrimSpace(cmd.ToolCallID)
	if wantID != "" && wantID != pending.ToolCallID {
		return Response{}, fmt.Errorf("%w: toolCallId does not match pending ask", ticket.ErrNoPendingAskUser)
	}

	leaseID := cmd.LeaseID
	if leaseID == "" {
		leaseID, err = sessionlib.NewLeaseID()
		if err != nil {
			return Response{}, err
		}
	}
	acquired, err := u.sessionState.AcquireSendLease(ctx, cmd.TicketID, cmd.AccountID, leaseID, u.leaseTimeout)
	if err != nil {
		return Response{}, err
	}
	switch acquired {
	case ticket.SessionLeaseAcquired:
	case ticket.SessionLeaseBusy:
		return Response{}, ticket.ErrBusy
	case ticket.SessionLeaseNotFound:
		return Response{}, fmt.Errorf("%w: session state not found", ticket.ErrInvalidSession)
	default:
		return Response{}, fmt.Errorf("%w: unknown lease result", ticket.ErrInvalidSession)
	}

	toolName := askuser.ToolName
	callID := pending.ToolCallID
	llm := content
	resultMsg := ticket.Message{
		ThreadID:     *state.ChatThreadID,
		AccountID:    &cmd.AccountID,
		Author:       ticket.AuthorSystem,
		Kind:         ticket.MessageKindToolResult,
		Message:      content,
		LLMContent:   &llm,
		ToolCallID:   &callID,
		ToolName:     &toolName,
		Significance: ticket.SignificanceTurn,
	}
	resultID, _, err := u.tickets.CreateMessage(ctx, resultMsg)
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, fmt.Errorf("create tool result: %w", err)
	}
	// Older unanswered asks (USER noise between HITL pauses) must not stay
	// unpaired — close them so history repair and pending-ask detection stay clean.
	if err := u.closeLeftoverPendingAsks(ctx, tk.OrganizationID, *state.ChatThreadID); err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, err
	}

	preclaimed, err := sessionlib.DrainStrandedInboundPending(ctx, u.sessionState, u.tickets, u.runtime.Conversations, u.runtime.Broadcast, cmd.TicketID)
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, fmt.Errorf("drain stranded inbound: %w", err)
	}

	prepared, err := u.runtime.PrepareHistory(ctx, cmd.AccountID, model, tk, state)
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, err
	}
	prepared.PreclaimedInbound = preclaimed
	resultRow, err := u.runtime.Conversations.GetMessage(ctx, conversations.GetMessage{
		OrganizationID: tk.OrganizationID, ThreadID: *state.ChatThreadID, MessageID: resultID,
	})
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, err
	}
	prepared.InitialCommitted = []conversations.Message{resultRow}

	threadState, err := u.runtime.Conversations.ThreadState(ctx, conversations.GetThread{
		OrganizationID: tk.OrganizationID, ThreadID: *state.ChatThreadID,
	})
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, err
	}
	return Response{MessageID: resultID, TurnID: threadState.OpenTurnID, Events: u.runtime.StreamAgentRun(ctx, sessionlib.TurnInput{
		AccountID: cmd.AccountID,
		TicketID:  cmd.TicketID,
		Model:     model,
		LeaseID:   leaseID,
	}, leaseID, prepared)}, nil
}

func (u *UseCase) closeLeftoverPendingAsks(ctx context.Context, organizationID, threadID string) error {
	const max = 8
	for range max {
		rows, err := u.runtime.Conversations.Tail(ctx, conversations.Tail{
			OrganizationID: organizationID, ThreadID: threadID, MaxRows: u.maxMessages,
		})
		if err != nil {
			return fmt.Errorf("list messages: %w", err)
		}
		leftover, ok := pendingask.Find(rows, conversations.ThreadChat)
		if !ok {
			return nil
		}
		toolName := askuser.ToolName
		callID := leftover.ToolCallID
		body := `{"ok":false,"error":"ask_user superseded by a later turn"}`
		msg := ticket.Message{
			ThreadID:     threadID,
			Author:       ticket.AuthorSystem,
			Kind:         ticket.MessageKindToolResult,
			Message:      "superseded",
			LLMContent:   &body,
			ToolCallID:   &callID,
			ToolName:     &toolName,
			Significance: ticket.SignificanceTurn,
		}
		if _, _, err := u.tickets.CreateMessage(ctx, msg); err != nil {
			return fmt.Errorf("close leftover ask_user: %w", err)
		}
	}
	return fmt.Errorf("too many leftover pending ask_user calls")
}
