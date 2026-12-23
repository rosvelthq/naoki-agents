package sessions

import (
	"errors"
	"io"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	enqueuesession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/enqueue"
	pressuresession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/pressure"
	deletesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/delete"
	listsessioninbounds "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/list"
	updatesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/update"
	"naokiagents/service/infrastructure/di"
)

type enqueueInboundRequest struct {
	Content       string   `json:"content"`
	AttachmentIDs []string `json:"attachmentIds,omitempty"`
	Model         string   `json:"model,omitempty"`
}

type pressureInboundRequest struct {
	Mode string `json:"mode,omitempty"`
}

type updateInboundRequest struct {
	Content       string    `json:"content"`
	AttachmentIDs *[]string `json:"attachmentIds"`
}

type InboundItemDTO struct {
	ID            string    `json:"id"`
	AccountID     string    `json:"accountId"`
	Delivery      string    `json:"delivery"`
	Content       string    `json:"content"`
	Model         *string   `json:"model,omitempty"`
	AttachmentIDs []string  `json:"attachmentIds,omitempty"`
	MessageID     *string   `json:"messageId,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

func (h *Handler) EnqueueInbound(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*enqueuesession.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req enqueueInboundRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := uc.Execute(r.Context(), enqueuesession.Command{
		AccountID:     accountID,
		TicketID:      r.PathValue("ticketId"),
		Content:       req.Content,
		AttachmentIDs: req.AttachmentIDs,
		Model:         req.Model,
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusAccepted, map[string]any{
		"inboundId": resp.InboundID,
		"messageId": resp.MessageID,
		"delivery":  resp.Delivery,
	})
}

func (h *Handler) PressureInbound(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*pressuresession.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req pressureInboundRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := uc.Execute(r.Context(), pressuresession.Command{
		AccountID: accountID,
		TicketID:  r.PathValue("ticketId"),
		Mode:      pressuresession.Mode(req.Mode),
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"delivery":     resp.Delivery,
		"updatedCount": resp.UpdatedCount,
	})
}

func (h *Handler) ListInbound(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*listsessioninbounds.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	resp, err := uc.Execute(r.Context(), listsessioninbounds.Command{
		AccountID: accountID,
		TicketID:  r.PathValue("ticketId"),
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	items := make([]InboundItemDTO, 0, len(resp.Items))
	for _, it := range resp.Items {
		items = append(items, InboundItemDTO{
			ID:            it.ID,
			AccountID:     it.AccountID,
			Delivery:      it.Delivery,
			Content:       it.Content,
			Model:         it.Model,
			AttachmentIDs: it.AttachmentIDs,
			MessageID:     it.MessageID,
			CreatedAt:     it.CreatedAt,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) UpdateInbound(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*updatesessioninbound.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req updateInboundRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := uc.Execute(r.Context(), updatesessioninbound.Command{
		AccountID:     accountID,
		TicketID:      r.PathValue("ticketId"),
		InboundID:     r.PathValue("inboundId"),
		Content:       req.Content,
		AttachmentIDs: req.AttachmentIDs,
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"id":            resp.ID,
		"content":       resp.Content,
		"attachmentIds": resp.AttachmentIDs,
		"delivery":      resp.Delivery,
	})
}

func (h *Handler) DeleteInbound(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*deletesessioninbound.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	if _, err := uc.Execute(r.Context(), deletesessioninbound.Command{
		AccountID: accountID,
		TicketID:  r.PathValue("ticketId"),
		InboundID: r.PathValue("inboundId"),
	}); err != nil {
		writeSessionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
