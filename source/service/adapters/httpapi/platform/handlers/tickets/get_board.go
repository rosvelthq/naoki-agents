package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getboard "naokiagents/service/core/application/usecases/tickets/capabilities/board/get"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

// GetBoard returns the cross-project board in a single payload: tickets from
// every INTERNAL tracker the caller may read (hydrated with labels, relations
// and member assignees), the visible projects, and the per-project membership
// index. An optional ?projectId= narrows it to one project's board.
//
// Per-project read access is enforced inside the use case: projects the caller
// cannot read are omitted rather than failing the whole request.
func (h *Handler) GetBoard(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.MustGet[input.CurrentOrganization](scope)
	uc := di.MustGet[*getboard.UseCase](scope)

	resp, err := uc.Execute(r.Context(), getboard.Command{
		AccountID: h.accountID(r),
		ProjectID: r.URL.Query().Get("projectId"),
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, boardDTO(org.ID(), resp))
}

func boardDTO(orgID string, resp getboard.Response) BoardDTO {
	tickets := make([]BoardTicketDTO, len(resp.Tickets))
	for i, t := range resp.Tickets {
		relations := make([]BoardRelationDTO, len(t.Relations))
		for j, rel := range t.Relations {
			relations[j] = BoardRelationDTO{
				Type:         rel.Type,
				ToTicketID:   rel.ToTicketID,
				ToTicketName: rel.ToTicketName,
			}
		}
		labels := t.Labels
		if labels == nil {
			labels = []string{}
		}
		tickets[i] = BoardTicketDTO{
			ID:                t.ID,
			OrganizationID:    orgID,
			Name:              t.Name,
			Kind:              t.Kind,
			Status:            t.Status,
			Substatus:         t.Substatus,
			Agentic:           AgenticString(t.Agentic),
			Priority:          t.Priority,
			Confidence:        t.Confidence,
			Effort:            EffortString(t.Effort),
			AssignedAgentID:   t.AssignedAgentID,
			AssignedMemberIDs: nonNilIDs(t.AssignedMemberIDs),
			ProjectID:         t.ProjectID,
			ProjectName:       t.ProjectName,
			TrackerID:         t.TrackerID,
			TrackerAlias:      t.TrackerAlias,
			Labels:            labels,
			Relations:         relations,
			CreatedAt:         t.CreatedAt,
			DueDate:           t.DueDate,
			UpdatedAt:         t.UpdatedAt,
			LastActivityAt:    t.LastActivityAt,
		}
	}

	projects := make([]BoardProjectDTO, len(resp.Projects))
	for i, p := range resp.Projects {
		projects[i] = BoardProjectDTO{ID: p.ID, Name: p.Name}
	}

	members := resp.MembersByProject
	if members == nil {
		members = map[string][]string{}
	}

	myRoles := resp.MyRoleByProject
	if myRoles == nil {
		myRoles = map[string]string{}
	}

	return BoardDTO{
		Tickets:          tickets,
		Projects:         projects,
		MembersByProject: members,
		MyRoleByProject:  myRoles,
	}
}
