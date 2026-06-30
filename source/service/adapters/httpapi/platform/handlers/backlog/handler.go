package backlog

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	generate "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	domainbacklog "naokiagents/service/core/domain/backlog"
)

// Handler exposes backlog generation over HTTP.
type Handler struct {
	generate *generate.UseCase
}

func NewHandler(generate *generate.UseCase) *Handler {
	return &Handler{generate: generate}
}

// ── Request / Response shapes ────────────────────────────────────────────────

type generateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ProductType string `json:"product_type"`
}

type backlogTaskJSON struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Tech            string `json:"tech,omitempty"`
	Priority        string `json:"priority"`
	EstimateTickets int    `json:"estimate_tickets"`
}

type backlogSectionJSON struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Icon     string            `json:"icon"`
	Children []backlogTaskJSON `json:"children"`
}

type storyItemJSON struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type storySectionJSON struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Children []storyItemJSON `json:"children"`
}

type routeItemJSON struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type routeSectionJSON struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Children []routeItemJSON `json:"children"`
}

type generateResponse struct {
	ProductType string               `json:"product_type,omitempty"`
	Backlog     []backlogSectionJSON `json:"backlog"`
	Stories     []storySectionJSON   `json:"stories"`
	Routes      []routeSectionJSON   `json:"routes"`
}

// ── Handler ──────────────────────────────────────────────────────────────────

// GenerateBacklog is a public endpoint: POST /v1/backlog/generate
func (h *Handler) GenerateBacklog(w http.ResponseWriter, r *http.Request) {
	var req generateRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.generate.Execute(r.Context(), generate.Command{
		Name:        req.Name,
		Description: req.Description,
		ProductType: domainbacklog.ProductType(req.ProductType),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "generate-backlog")
		return
	}

	resp := toResponseJSON(res.Backlog)
	resp.ProductType = string(res.Backlog.ProductType)

	httputil.WriteJSON(w, http.StatusOK, resp)
}

// ── Mapping ──────────────────────────────────────────────────────────────────

func toResponseJSON(b domainbacklog.Backlog) generateResponse {
	sections := make([]backlogSectionJSON, 0, len(b.Sections))
	for _, s := range b.Sections {
		tasks := make([]backlogTaskJSON, 0, len(s.Children))
		for _, t := range s.Children {
			tasks = append(tasks, backlogTaskJSON{
				ID:              t.ID,
				Title:           t.Title,
				Tech:            t.Tech,
				Priority:        string(t.Priority),
				EstimateTickets: t.EstimateTickets,
			})
		}
		sections = append(sections, backlogSectionJSON{
			ID:       s.ID,
			Title:    s.Title,
			Icon:     s.Icon,
			Children: tasks,
		})
	}

	stories := make([]storySectionJSON, 0, len(b.Stories))
	for _, s := range b.Stories {
		items := make([]storyItemJSON, 0, len(s.Children))
		for _, i := range s.Children {
			items = append(items, storyItemJSON{
				ID:          i.ID,
				Title:       i.Title,
				Description: i.Description,
			})
		}
		stories = append(stories, storySectionJSON{
			ID:       s.ID,
			Title:    s.Title,
			Children: items,
		})
	}

	routes := make([]routeSectionJSON, 0, len(b.Routes))
	for _, s := range b.Routes {
		items := make([]routeItemJSON, 0, len(s.Children))
		for _, i := range s.Children {
			items = append(items, routeItemJSON{
				ID:    i.ID,
				Title: i.Title,
			})
		}
		routes = append(routes, routeSectionJSON{
			ID:       s.ID,
			Title:    s.Title,
			Children: items,
		})
	}

	return generateResponse{
		Backlog: sections,
		Stories: stories,
		Routes:  routes,
	}
}
