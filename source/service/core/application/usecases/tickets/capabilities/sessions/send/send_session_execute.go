package send

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/pendingask"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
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
	if strings.TrimSpace(cmd.Content) == "" && len(cmd.AttachmentIDs) == 0 {
		return Response{}, fmt.Errorf("%w: content required", ticket.ErrInvalidSession)
	}
	if err := checkWithinQuota(ctx, u.entitlements, u.monthlyLimits, u.llm, model); err != nil {
		return Response{}, err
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
	if _, pending := pendingask.Find(rows, conversations.ThreadChat); pending {
		return Response{}, ticket.ErrSessionAwaitingUser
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

	preclaimed, err := sessionlib.DrainStrandedInboundPending(ctx, u.sessionState, u.tickets, u.runtime.Conversations, u.runtime.Broadcast, cmd.TicketID)
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, fmt.Errorf("drain stranded inbound: %w", err)
	}

	prepared, err := u.runtime.PrepareRun(ctx, cmd.AccountID, cmd.Content, model, cmd.AttachmentIDs, cmd.ClientMessageID, tk, state)
	if err != nil {
		_ = u.sessionState.ReleaseSendLease(context.Background(), cmd.TicketID, leaseID)
		return Response{}, err
	}
	prepared.PreclaimedInbound = preclaimed

	messageID := prepared.InitialCommitted[0].ID
	return Response{MessageID: messageID, TurnID: messageID, Events: u.runtime.StreamAgentRun(ctx, sessionlib.TurnInput{
		AccountID: cmd.AccountID,
		TicketID:  cmd.TicketID,
		Model:     model,
		LeaseID:   leaseID,
	}, leaseID, prepared)}, nil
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
