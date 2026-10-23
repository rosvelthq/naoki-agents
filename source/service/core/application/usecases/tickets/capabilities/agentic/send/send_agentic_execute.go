package send

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/pendingask"
	agenticlib "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/library"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	content := strings.TrimSpace(cmd.Content)
	if content == "" {
		return Response{}, fmt.Errorf("%w: content required", ticket.ErrInvalidAgenticSend)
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
	if err := checkWithinQuota(ctx, u.entitlements, u.monthlyLimits, u.llm, model); err != nil {
		return Response{}, err
	}
	th, err := u.tickets.GetThreadByID(ctx, cmd.ThreadID)
	if err != nil {
		return Response{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return Response{}, fmt.Errorf("%w: thread not found", ticket.ErrInvalidAgenticSend)
	}
	if th.Type != ticket.ThreadDiscussion {
		// Agentic hangs LOOP replies off the mention — DISCUSSION only (not SYSTEM job transcripts).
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
	agents, err := u.orgAgents.ListByOrganization(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list agents: %w", err)
	}
	agent, err := agenticlib.ResolveMentionedAgent(content, agents)
	if err != nil {
		return Response{}, err
	}
	rows, err := u.runtime.Conversations.Tail(ctx, conversations.Tail{
		OrganizationID: tk.OrganizationID, ThreadID: cmd.ThreadID, MaxRows: u.maxMessages,
	})
	if err != nil {
		return Response{}, fmt.Errorf("list messages: %w", err)
	}
	if _, pending := pendingask.Find(rows, conversations.ThreadDiscussion); pending {
		return Response{}, ticket.ErrAgenticAwaitingUser
	}
	parentID, err := u.resolveParent(ctx, cmd)
	if err != nil {
		return Response{}, err
	}
	prepared, err := u.runtime.PrepareTurn(ctx, tk, agent, cmd.ThreadID, model)
	if err != nil {
		return Response{}, err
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
	var validated []interfaces.ValidatedAttachment
	if u.attachments != nil && len(cmd.AttachmentIDs) > 0 {
		validated, err = u.attachments.ValidatePending(ctx, tk.OrganizationID, cmd.ThreadID, cmd.AccountID, cmd.AttachmentIDs)
		if err != nil {
			_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
			return Response{}, err
		}
	}

	accountID := cmd.AccountID
	userMsg := ticket.Message{ThreadID: cmd.ThreadID, ParentMessageID: parentID, AccountID: &accountID,
		ID: cmd.ClientMessageID, Author: ticket.AuthorUser, Kind: ticket.MessageKindProse, Message: content, Significance: ticket.SignificanceTurn}
	var userCreatedAt time.Time
	create := func(c context.Context) (string, error) {
		id, at, err := u.tickets.CreateMessage(c, userMsg)
		if err != nil {
			return "", fmt.Errorf("create message: %w", err)
		}
		userCreatedAt = at
		return id, nil
	}
	var userMsgID string
	if u.attachments != nil {
		userMsgID, err = u.attachments.CreateLinked(ctx, tk.OrganizationID, validated, create)
	} else {
		userMsgID, err = create(ctx)
	}
	if err != nil {
		_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
		return Response{}, err
	}
	userMsg.ID, userMsg.CreatedAt = userMsgID, userCreatedAt
	u.runtime.Publish(ctx, th.TicketID, userMsg)
	userRow, err := u.runtime.Conversations.GetMessage(ctx, conversations.GetMessage{
		OrganizationID: tk.OrganizationID, ThreadID: cmd.ThreadID, MessageID: userMsgID,
	})
	if err != nil {
		_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
		return Response{}, err
	}
	prepared.InitialCommitted = []conversations.Message{userRow}
	userLLM := output.LLMMessage{Role: output.LLMRoleUser, Content: content}
	if u.attachments != nil && len(validated) > 0 {
		threadAtts := make([]thread.MessageAttachment, len(validated))
		for i, v := range validated {
			threadAtts[i] = thread.MessageAttachment{
				ObjectID:    v.ObjectID,
				ContentType: v.ContentType,
				Purpose:     v.Purpose,
				Position:    v.Position,
			}
		}
		if err := u.attachments.ApplyToUserMessage(ctx, &userLLM, threadAtts, model); err != nil {
			_ = u.leases.ReleaseAgenticSendLease(context.Background(), cmd.ThreadID, leaseID)
			return Response{}, err
		}
	}
	prepared.History = append(prepared.History, userLLM)
	replyParent := userMsgID
	if parentID != nil {
		replyParent = *parentID
	}
	run := agenticlib.RunTurnInput{
		AccountID: cmd.AccountID, ThreadID: cmd.ThreadID, Model: model, Ticket: tk, Agent: agent,
		Prepared: prepared, ReplyParent: replyParent, LeaseID: leaseID,
	}
	if cmd.Stream {
		return Response{
			UserMessageID: userMsgID,
			TurnID:        userMsgID,
			AgentID:       agent.ID,
			AgentName:     agent.Name,
			Events:        u.runtime.StreamRunTurn(ctx, run),
		}, nil
	}
	go u.runtime.RunTurn(context.WithoutCancel(ctx), run)
	return Response{UserMessageID: userMsgID, TurnID: userMsgID, AgentID: agent.ID, AgentName: agent.Name}, nil
}

func (u *UseCase) resolveParent(ctx context.Context, cmd Command) (*string, error) {
	if cmd.ParentMessageID == nil || *cmd.ParentMessageID == "" {
		return nil, nil
	}
	parent, err := u.tickets.GetMessageByID(ctx, *cmd.ParentMessageID)
	if err != nil {
		return nil, fmt.Errorf("get parent message: %w", err)
	}
	if parent == nil {
		return nil, ticket.ErrParentMessageNotFound
	}
	if parent.ParentMessageID != nil && *parent.ParentMessageID != "" {
		return nil, ticket.ErrNestedReply
	}
	if parent.ThreadID != cmd.ThreadID {
		return nil, ticket.ErrParentThreadMismatch
	}
	return cmd.ParentMessageID, nil
}

func checkWithinQuota(ctx context.Context, entitlements interfaces.EntitlementsService, monthly interfaces.MonthlyLLMLimitService, llm output.LLMClient, model string) error {
	orgID := input.OrganizationIDFromContext(ctx)
	if orgID == "" {
		return nil
	}
	if monthly != nil {
		if err := monthly.Check(ctx, orgID); err != nil {
			return err
		}
	}
	if entitlements == nil {
		return nil
	}
	if router, ok := llm.(output.OrgLLMCredentialRouter); ok {
		usesOrg, err := router.UsesOrgCredential(ctx, model)
		if err != nil {
			return err
		}
		if usesOrg {
			return nil
		}
	}
	return entitlements.CheckWithinQuota(ctx, orgID)
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
