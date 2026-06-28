package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	"naokiagents/service/core/domain/backlog"
)

func (h *Handler) CreateProjectFromBacklog(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateProjectFromBacklogRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}

	bl := toBacklogDomain(req.Backlog)
	if bl.ProductType == "" {
		bl.ProductType = backlog.ProductType(req.ProductType)
	}

	resp, err := h.createFromBacklog.Execute(r.Context(), createbacklog.Command{
		AccountID:      acct.ID,
		OrganizationID: h.organizationID(r),
		Name:           req.Name,
		Description:    req.Description,
		Backlog:        bl,
		Clarifications: toClarificationsDomain(req.Clarifications),
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, CreateProjectFromBacklogResponse{
		ProjectID:      resp.ProjectID,
		ProjectName:    resp.ProjectName,
		TrackerID:      resp.TrackerID,
		TicketID:       resp.TicketID,
		TicketsCreated: resp.TicketsCreated,
		AgentID:        resp.AgentID,
		AgentName:      resp.AgentName,
		SkillID:        resp.SkillID,
		SkillName:      resp.SkillName,
	})
}

func toClarificationsDomain(in []ClarificationJSON) []createbacklog.Clarification {
	if len(in) == 0 {
		return nil
	}
	out := make([]createbacklog.Clarification, 0, len(in))
	for _, c := range in {
		out = append(out, createbacklog.Clarification{Question: c.Question, Answer: c.Answer})
	}
	return out
}

func toBacklogDomain(b BacklogJSON) backlog.Backlog {
	sections := make([]backlog.BacklogSection, 0, len(b.Sections))
	for _, s := range b.Sections {
		tasks := make([]backlog.BacklogTask, 0, len(s.Children))
		for _, t := range s.Children {
			tasks = append(tasks, backlog.BacklogTask{
				ID:              t.ID,
				Title:           t.Title,
				Tech:            t.Tech,
				Priority:        backlog.Priority(t.Priority),
				EstimateTickets: t.EstimateTickets,
			})
		}
		sections = append(sections, backlog.BacklogSection{
			ID:       s.ID,
			Title:    s.Title,
			Icon:     s.Icon,
			Children: tasks,
		})
	}

	stories := make([]backlog.StorySection, 0, len(b.Stories))
	for _, ss := range b.Stories {
		items := make([]backlog.StoryItem, 0, len(ss.Children))
		for _, si := range ss.Children {
			items = append(items, backlog.StoryItem{
				ID:          si.ID,
				Title:       si.Title,
				Description: si.Description,
			})
		}
		stories = append(stories, backlog.StorySection{
			ID:       ss.ID,
			Title:    ss.Title,
			Children: items,
		})
	}

	routes := make([]backlog.RouteSection, 0, len(b.Routes))
	for _, rs := range b.Routes {
		items := make([]backlog.RouteItem, 0, len(rs.Children))
		for _, ri := range rs.Children {
			items = append(items, backlog.RouteItem{
				ID:    ri.ID,
				Title: ri.Title,
			})
		}
		routes = append(routes, backlog.RouteSection{
			ID:       rs.ID,
			Title:    rs.Title,
			Children: items,
		})
	}

	return backlog.Backlog{
		ProductType: backlog.ProductType(b.ProductType),
		Sections:    sections,
		Stories:     stories,
		Routes:      routes,
	}
}
