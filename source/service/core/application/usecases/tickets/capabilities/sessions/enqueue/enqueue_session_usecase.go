package enqueue

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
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
