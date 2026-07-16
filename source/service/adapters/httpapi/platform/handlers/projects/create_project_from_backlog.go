package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	"naokiagents/service/core/domain/backlog"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateProjectFromBacklog(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*createbacklog.UseCase](scope)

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

	resp, err := uc.Execute(r.Context(), createbacklog.Command{
		AccountID:      acct.ID,
		Name:           req.Name,
		Description:    req.Description,
		Backlog:        bl,
		Clarifications: toClarificationsDomain(req.Clarifications),
		DesignStyle:    req.DesignStyle,
		Repositories:   toPlannedRepositoriesDomain(req.Repositories),
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, CreateProjectFromBacklogResponse{
		ProjectID:               resp.ProjectID,
		ProjectName:             resp.ProjectName,
		TrackerID:               resp.TrackerID,
		TicketID:                resp.TicketID,
		TicketKind:              resp.TicketKind,
		ChatThreadID:            resp.ChatThreadID,
		TicketsCreated:          resp.TicketsCreated,
		AgentID:                 resp.AgentID,
		AgentName:               resp.AgentName,
		SkillID:                 resp.SkillID,
		SkillName:               resp.SkillName,
		SpecializedSkills:       toSkillRefsDTO(resp.SpecializedSkills),
		RepositoriesInitialized: toRepositoryInitializationRefsDTO(resp.RepositoriesInitialized),
	})
}

func toSkillRefsDTO(in []createbacklog.SkillRef) []SkillRef {
	if len(in) == 0 {
		return nil
	}
	out := make([]SkillRef, 0, len(in))
	for _, sk := range in {
		out = append(out, SkillRef{ID: sk.ID, Name: sk.Name})
	}
	return out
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

func toPlannedRepositoriesDomain(in []PlannedRepositoryJSON) []createbacklog.PlannedRepository {
	if len(in) == 0 {
		return nil
	}
	out := make([]createbacklog.PlannedRepository, 0, len(in))
	for _, repo := range in {
		out = append(out, createbacklog.PlannedRepository{
			Name:         repo.Name,
			Role:         repo.Role,
			Description:  repo.Description,
			ProductType:  repo.ProductType,
			TemplateHint: repo.TemplateHint,
		})
	}
	return out
}

func toRepositoryInitializationRefsDTO(in []createbacklog.RepositoryInitializationRef) []RepositoryInitializationRef {
	if len(in) == 0 {
		return nil
	}
	out := make([]RepositoryInitializationRef, 0, len(in))
	for _, repo := range in {
		out = append(out, RepositoryInitializationRef{
			Name:       repo.Name,
			Role:       repo.Role,
			TemplateID: repo.TemplateID,
			JobID:      repo.JobID,
		})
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
