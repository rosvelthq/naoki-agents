package enqueue

import (
	"context"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	models        interfaces.ModelPolicyService
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
	attachments   interfaces.MessageAttachmentsService
	entitlements  interfaces.EntitlementsService
	broadcast     interfaces.BroadcastService
	defaultModel  string
}

func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	defaultModel string,
) *UseCase {
	if tickets == nil || ticketMembers == nil || sessionState == nil {
		panic("enqueue session: required dependency is nil")
	}
	return &UseCase{
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
		defaultModel:  defaultModel,
	}
}

func (u *UseCase) WithAttachments(attachments interfaces.MessageAttachmentsService) *UseCase {
	u.attachments = attachments
	return u
}

func (u *UseCase) WithEntitlements(entitlements interfaces.EntitlementsService) *UseCase {
	u.entitlements = entitlements
	return u
}

func (u *UseCase) WithBroadcast(broadcast interfaces.BroadcastService) *UseCase {
	u.broadcast = broadcast
	return u
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// WithModelPolicy applies the organization's model catalog copy (L5).
func (u *UseCase) WithModelPolicy(models interfaces.ModelPolicyService) *UseCase {
	u.models = models
	return u
}

func (u *UseCase) policyModel(ctx context.Context, requested string) (string, error) {
	if u.models == nil {
		return requested, nil
	}
	return u.models.Resolve(ctx, requested, llmmodelpolicy.PurposeSession, u.defaultModel)
}
