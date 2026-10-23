package answer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/askuser"
	"naokiagents/service/core/application/library/pendingask"
	agenticlib "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/library"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	content := strings.TrimSpace(cmd.Content)
	if content == "" {
		return Response{}, fmt.Errorf("%w: answer content required", ticket.ErrInvalidAgenticSend)
	}
	requested, err := u.policyModel(ctx, cmd.Model)
	if err != nil {
		return Response{}, err
	}
	model, err := sessionlib.ResolveModel(requested, u.defaultModel)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %v", ticket.ErrInvalidAgenticSend, err)
	}
	// Pricing refusals are surfaced inside the turn by the runner's failure notice.
	// The strict client checks again before sending anything to the provider.
	if err := u.llm.PreflightModel(ctx, model); err != nil && !errors.Is(err, appvars.ErrModelNotPriced) {
		return Response{}, fmt.Errorf("%w: %v", ticket.ErrInvalidAgenticSend, err)
	}
	th, err := u.tickets.GetThreadByID(ctx, cmd.ThreadID)
	if err != nil {
		return Response{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return Response{}, fmt.Errorf("%w: thread not found", ticket.ErrInvalidAgenticSend)
	}
	if th.Type != ticket.ThreadDiscussion {
		return Response{}, fmt.Errorf("%w: agentic requires a DISCUSSION thread", ticket.ErrInvalidAgenticSend)
	}
	if th.TicketID == "" {
		return Response{}, fmt.Errorf("%w: ticket not found", ticket.ErrInvalidAgenticSend)
	}
	tk, err := u.tickets.GetByID(ctx, th.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return Response{}, fmt.Errorf("%w: ticket not found", ticket.ErrInvalidAgenticSend)
	}
	rows, err := u.runtime.Conversations.Tail(ctx, conversations.Tail{
		OrganizationID: tk.OrganizationID, ThreadID: cmd.ThreadID, MaxRows: u.maxMessages,
	})
	if err != nil {
		return Response{}, fmt.Errorf("list messages: %w", err)
	}
	pending, ok := pendingask.Find(rows, conversations.ThreadDiscussion)
	if !ok {
		return Response{}, ticket.ErrNoPendingAskUser
	}
	if wantID := strings.TrimSpace(cmd.MessageID); wantID != "" && wantID != pending.MessageID {
		return Response{}, fmt.Errorf("%w: message id does not match pending ask", ticket.ErrNoPendingAskUser)
	}
	if wantID := strings.TrimSpace(cmd.ToolCallID); wantID != "" && wantID != pending.ToolCallID {
		return Response{}, fmt.Errorf("%w: toolCallId does not match pending ask", ticket.ErrNoPendingAskUser)
	}
	if pending.ParentMessageID == "" || pending.AgentID == "" {
		return Response{}, fmt.Errorf("%w: pending ask missing parent or agent", ticket.ErrInvalidAgenticSend)
	}
	agents, err := u.orgAgents.ListByOrganization(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list agents: %w", err)
	}
	var agent *organization.Agent
	for i := range agents {
		if agents[i].ID == pending.AgentID {
			agent = &agents[i]
			break
		}
	}
	if agent == nil || agent.Status != organization.AgentStatusActive {
		return Response{}, ticket.ErrMentionedAgentNotFound
	}
	leaseID, err := agenticlib.NewLeaseID()
	if err != nil {
		return Response{}, err
	}
	acquired, err := u.leases.AcquireAgenticSendLease(ctx, cmd.ThreadID, cmd.AccountID, leaseID, u.leaseTimeout)
	if err != nil {
		return Response{}, fmt.Errorf("acquire agentic lease: %w", err)
	}
	switch acquired {
	case ticket.AgenticLeaseAcquired:
	case ticket.AgenticLeaseBusy:
		return Response{}, ticket.ErrAgenticBusy
	case ticket.AgenticLeaseNotFound:
		return Response{}, fmt.Errorf("%w: thread not found", ticket.ErrInvalidAgenticSend)
	default:
		return Response{}, fmt.Errorf("%w: unknown lease result", ticket.ErrInvalidAgenticSend)
	}
	toolName, callID, parentID, llm := askuser.ToolName, pending.ToolCallID, pending.ParentMessageID, content
	accountID := cmd.AccountID
	resultMsg := ticket.Message{ThreadID: cmd.ThreadID, ParentMessageID: &parentID, AccountID: &accountID, Author: ticket.AuthorSystem,
		Kind: ticket.MessageKindToolResult, Message: content, LLMContent: &llm, ToolCallID: &callID, ToolName: &toolName, Significance: ticket.SignificanceTurn}
	resultID, resultAt, err := u.tickets.CreateMessage(ctx, resultMsg)
	if err != nil {
		_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
		return Response{}, fmt.Errorf("create tool result: %w", err)
	}
	resultMsg.ID, resultMsg.CreatedAt = resultID, resultAt
	u.runtime.Publish(ctx, th.TicketID, resultMsg)
	prepared, err := u.runtime.PrepareTurn(ctx, tk, agent, cmd.ThreadID, model)
	if err != nil {
		_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
		return Response{}, err
	}
	resultRow, err := u.runtime.Conversations.GetMessage(ctx, conversations.GetMessage{
		OrganizationID: tk.OrganizationID, ThreadID: cmd.ThreadID, MessageID: resultID,
	})
	if err != nil {
		_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
		return Response{}, err
	}
	prepared.InitialCommitted = []conversations.Message{resultRow}
	threadState, err := u.runtime.Conversations.ThreadState(ctx, conversations.GetThread{
		OrganizationID: tk.OrganizationID, ThreadID: cmd.ThreadID,
	})
	if err != nil {
		_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
		return Response{}, err
	}
	run := agenticlib.RunTurnInput{AccountID: cmd.AccountID, ThreadID: cmd.ThreadID,
		Model: model, Ticket: tk, Agent: agent, Prepared: prepared, ReplyParent: parentID, LeaseID: leaseID}
	if cmd.Stream {
		return Response{
			ToolResultMessageID: resultID,
			TurnID:              threadState.OpenTurnID,
			AgentID:             agent.ID,
			AgentName:           agent.Name,
			ToolCallID:          callID,
			Events:              u.runtime.StreamRunTurn(ctx, run),
		}, nil
	}
	go u.runtime.RunTurn(context.WithoutCancel(ctx), run)
	return Response{ToolResultMessageID: resultID, TurnID: threadState.OpenTurnID, AgentID: agent.ID, AgentName: agent.Name, ToolCallID: callID}, nil
}
