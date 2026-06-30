package chat

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	archiveconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/archive"
	createconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/create"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	listconversations "naokiagents/service/core/application/usecases/chat/resources/conversations/list"
	updateconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/update"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateConversation(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*createconversation.UseCase](scope)

	var req createConversationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), createconversation.Command{
		AccountID: accountID,
		Title:     req.Title,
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.Resolve[input.CurrentOrganization](scope)
	uc := di.Resolve[*listconversations.UseCase](scope)
	archived, _ := strconv.ParseBool(r.URL.Query().Get("archived"))
	resp, err := uc.Execute(r.Context(), listconversations.Command{
		AccountID: accountID,
		Archived:  archived,
	})
	if err != nil {
		writeChatError(w, err)
		return
	}

	items := make([]conversationDTO, len(resp.Items))
	for i, conv := range resp.Items {
		items[i] = conversationDTO{
			ID:             conv.ID,
			OrganizationID: org.ID(),
			Title:          conv.Title,
			CreatedAt:      conv.CreatedAt,
			UpdatedAt:      conv.UpdatedAt,
			ArchivedAt:     conv.ArchivedAt,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, listConversationsResponse{Conversations: items})
}

func (h *Handler) GetConversation(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*getconversation.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getconversation.Command{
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*updateconversation.UseCase](scope)
	_, err = uc.Execute(r.Context(), updateconversation.Command{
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
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*archiveconversation.UseCase](scope)
	_, err = uc.Execute(r.Context(), archiveconversation.Command{
		AccountID:      accountID,
		ConversationID: r.PathValue("id"),
	})
	if err != nil {
		writeChatError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
