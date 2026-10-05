package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByThread(r, r.PathValue("threadId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.MustGet[input.CurrentOrganization](scope)
	uc := di.MustGet[*listmessages.UseCase](scope)
	id := r.PathValue("threadId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listmessages.Command{
		AccountID: h.accountID(r),
		ThreadID:  id,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]MessageDTO, len(resp.Items))
	for i, m := range resp.Items {
		dto := MessageDTO{
			ID:              m.ID,
			OrganizationID:  org.ID(),
			ParentMessageID: m.ParentMessageID,
			AccountID:       m.AccountID,
			AgentID:         m.AgentID,
			Author:          m.Author,
			Message:         m.Message,
			Kind:            m.Kind,
			ToolCallID:      m.ToolCallID,
			ToolName:        m.ToolName,
			Significance:    m.Significance,
			CreatedAt:       m.CreatedAt,
		}
		for _, tc := range m.ToolCalls {
			call := MessageToolCallDTO{
				ID:           tc.ID,
				Name:         tc.Name,
				HumanPreview: tc.HumanPreview,
				Position:     tc.Position,
			}
			if tc.Interaction != nil {
				call.Interaction = &MessageInteractionDTO{
					Kind:        tc.Interaction.Kind,
					Question:    tc.Interaction.Question,
					Options:     tc.Interaction.Options,
					AllowCustom: tc.Interaction.AllowCustom,
				}
			}
			dto.ToolCalls = append(dto.ToolCalls, call)
		}
		for _, att := range m.Attachments {
			dto.Attachments = append(dto.Attachments, MessageAttachmentDTO{
				ObjectID:    att.ObjectID,
				ContentType: att.ContentType,
				Purpose:     att.Purpose,
				SignedURL:   att.SignedURL,
			})
		}
		items[i] = dto
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[MessageDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
