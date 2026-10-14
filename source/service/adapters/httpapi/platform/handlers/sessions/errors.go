package sessions

import (
	"errors"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	"naokiagents/service/core/domain/ticket"
)

type sendMessageRequest struct {
	Content       string   `json:"content"`
	AttachmentIDs []string `json:"attachmentIds,omitempty"`
	Model         string   `json:"model,omitempty"`
}

type transitionRequest struct {
	Status string `json:"status"`
}

// SessionDTO is the HTTP shape for InteractiveSession (OpenAPI).
type SessionDTO struct {
	ID             string                `json:"id"`
	Name           string                `json:"name"`
	Description    string                `json:"description"`
	Status         string                `json:"status"`
	Substatus      string                `json:"subStatus"`
	Kind           string                `json:"kind"`
	ChatThreadID   string                `json:"chatThreadId,omitempty"`
	TurnCount      int                   `json:"turnCount,omitempty"`
	SendInProgress bool                  `json:"sendInProgress,omitempty"`
	ForkedFrom     *SessionForkedFromDTO `json:"forkedFrom"`
	Origin         *SessionOriginDTO     `json:"origin"`
	CreatedAt      time.Time             `json:"createdAt,omitempty"`
	UpdatedAt      time.Time             `json:"updatedAt,omitempty"`
}

type SessionOriginDTO struct {
	ThreadID string `json:"threadId"`
	Position int64  `json:"position"`
}

func originDTO(origin *ticket.Origin) *SessionOriginDTO {
	if origin == nil {
		return nil
	}
	return &SessionOriginDTO{ThreadID: origin.ThreadID, Position: origin.Position}
}

type SessionForkedFromDTO struct {
	TicketID string `json:"ticketId"`
	Name     string `json:"name"`
	TurnID   string `json:"turnId"`
}

func forkedFromDTO(ticketID, name, turnID string) *SessionForkedFromDTO {
	if ticketID == "" {
		return nil
	}
	return &SessionForkedFromDTO{TicketID: ticketID, Name: name, TurnID: turnID}
}

type MessageDTO struct {
	ID          string                 `json:"id"`
	AccountID   *string                `json:"accountId,omitempty"`
	Author      string                 `json:"author"`
	Message     string                 `json:"message"`
	Kind        string                 `json:"kind,omitempty"`
	ToolCallID  *string                `json:"toolCallId,omitempty"`
	ToolName    *string                `json:"toolName,omitempty"`
	ToolCalls   []MessageToolCallDTO   `json:"toolCalls,omitempty"`
	Attachments []MessageAttachmentDTO `json:"attachments,omitempty"`
	CreatedAt   time.Time              `json:"createdAt"`
	PublishedAt *time.Time             `json:"publishedAt,omitempty"`
}

type MessageAttachmentDTO struct {
	ObjectID    string `json:"objectId"`
	ContentType string `json:"contentType"`
	Purpose     string `json:"purpose,omitempty"`
	SignedURL   string `json:"signedUrl,omitempty"`
}

type MessageToolCallDTO struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	HumanPreview string                 `json:"humanPreview,omitempty"`
	Position     int                    `json:"position"`
	Interaction  *MessageInteractionDTO `json:"interaction,omitempty"`
}

type MessageInteractionDTO struct {
	Kind        string   `json:"kind"`
	Question    string   `json:"question"`
	Options     []string `json:"options,omitempty"`
	AllowCustom bool     `json:"allowCustom"`
}

func writeSessionError(w http.ResponseWriter, err error) {
	if usecasehttperr.WriteModelPolicyError(w, err) || usecasehttperr.WriteBillingLimitError(w, err) || usecasehttperr.WriteMonthlyLLMLimitError(w, err) {
		return
	}
	var invalidTransition ticket.InvalidTransitionError
	switch {
	case errors.Is(err, ticket.ErrInvalidSession), errors.Is(err, ticket.ErrNotInteractive):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.As(err, &invalidTransition):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ticket.ErrNotFound), errors.Is(err, ticket.ErrInboundNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ticket.ErrNotMember):
		httputil.WriteError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ticket.ErrBusy),
		errors.Is(err, ticket.ErrSessionAwaitingUser),
		errors.Is(err, ticket.ErrNoPendingAskUser),
		errors.Is(err, ticket.ErrInboundNotPending):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	default:
		httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}

func accountIDOrError(w http.ResponseWriter, h *Handler, r *http.Request) (string, bool) {
	accountID, ok := h.accountID(r)
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "auth required")
		return "", false
	}
	return accountID, true
}
