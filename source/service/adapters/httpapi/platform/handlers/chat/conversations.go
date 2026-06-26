package chat

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	archiveconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/archive"
	createconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/create"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	listconversations "naokiagents/service/core/application/usecases/chat/resources/conversations/list"
	updateconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/update"
)

func (h *Handler) CreateConversation(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req createConversationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := h.createConversation.Execute(r.Context(), createconversation.Command{
		OrganizationID: h.organizationID(r),
		AccountID:      accountID,
		Title:          req.Title,
	})
	if err != nil {
		writeChatError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, conversationDTO{
		ID:        resp.ID,
		Title:     resp.Title,
		CreatedAt: resp.CreatedAt,
		UpdatedAt: resp.UpdatedAt,
	})
}

func (h *Handler) ListConversations(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	archived, _ := strconv.ParseBool(r.URL.Query().Get("archived"))
	resp, err := h.listConversations.Execute(r.Context(), listconversations.Command{
		OrganizationID: h.organizationID(r),
		AccountID:      accountID,
		Archived:       archived,
	})
	if err != nil {
		writeChatError(w, err)
		return
	}
	items := make([]conversationDTO, len(resp.Items))
	for i, conv := range resp.Items {
		items[i] = conversationDTO{
			ID:         conv.ID,
			Title:      conv.Title,
			CreatedAt:  conv.CreatedAt,
			UpdatedAt:  conv.UpdatedAt,
			ArchivedAt: conv.ArchivedAt,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, listConversationsResponse{Conversations: items})
}

func (h *Handler) GetConversation(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	resp, err := h.getConversation.Execute(r.Context(), getconversation.Command{
		OrganizationID: h.organizationID(r),
		AccountID:      accountID,
		ConversationID: r.PathValue("id"),
	})
	if err != nil {
		writeChatError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, conversationDTO{
		ID:         resp.ID,
		Title:      resp.Title,
		CreatedAt:  resp.CreatedAt,
		UpdatedAt:  resp.UpdatedAt,
		ArchivedAt: resp.ArchivedAt,
	})
}

func (h *Handler) UpdateConversation(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req updateConversationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if req.Archived != nil && *req.Archived {
		h.archiveConversationByID(w, r, accountID)
		return
	}
	_, err := h.updateConversation.Execute(r.Context(), updateconversation.Command{
		OrganizationID: h.organizationID(r),
		AccountID:      accountID,
		ConversationID: r.PathValue("id"),
		Title:          req.Title,
	})
	if err != nil {
		writeChatError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ArchiveConversation(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	h.archiveConversationByID(w, r, accountID)
}

func (h *Handler) archiveConversationByID(w http.ResponseWriter, r *http.Request, accountID string) {
	_, err := h.archiveConversation.Execute(r.Context(), archiveconversation.Command{
		OrganizationID: h.organizationID(r),
		AccountID:      accountID,
		ConversationID: r.PathValue("id"),
	})
	if err != nil {
		writeChatError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
