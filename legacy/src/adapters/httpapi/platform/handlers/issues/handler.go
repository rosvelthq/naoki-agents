package issues

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"

	createissue "naokiagents/core/application/usecases/issues/create"
	deleteissue "naokiagents/core/application/usecases/issues/delete"
	getissue "naokiagents/core/application/usecases/issues/get"
	listissues "naokiagents/core/application/usecases/issues/list"
	"naokiagents/core/application/usecases/issues/nextprocessable"
	transitionstatus "naokiagents/core/application/usecases/issues/transition"
	updateissue "naokiagents/core/application/usecases/issues/update"
	"naokiagents/core/ports/output"

	"naokiagents/adapters/httpapi/platform/internal/httputil"
)

// Config carries the dependencies the issues handler needs.
type Config struct {
	Repo       output.InternalIssueRepository
	EventStore output.IssueEventStore
	DB         *sql.DB // direct DB access for FK cleanup on delete
	Logger     output.Logger
}

// Handler implements all issue-scoped HTTP endpoints.
type Handler struct {
	repo       output.InternalIssueRepository
	eventStore output.IssueEventStore
	db         *sql.DB
	logger     output.Logger
}

// NewHandler creates a Handler from the given configuration.
func NewHandler(cfg Config) *Handler {
	logger := cfg.Logger
	if logger == nil {
		logger = &nopLogger{}
	}
	return &Handler{
		repo:       cfg.Repo,
		eventStore: cfg.EventStore,
		db:         cfg.DB,
		logger:     logger,
	}
}

// ---------------------------------------------------------------------------
// POST /projects/{id}/issues — create
// ---------------------------------------------------------------------------

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")

	var req CreateIssueRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	if req.Title == "" {
		httputil.WriteError(w, http.StatusBadRequest, "title is required")
		return
	}

	uc := createissue.NewCreateIssue(h.repo, h.logger)
	if h.eventStore != nil {
		uc.SetEventStore(h.eventStore)
	}
	iss, err := uc.Execute(r.Context(), createissue.Command{
		ProjectID:   projectID,
		Title:       req.Title,
		Description: req.Description,
		Priority:    req.Priority,
		Labels:      req.Labels,
		Assignee:    req.Assignee,
		DueDate:     req.DueDate,
		Source:      req.Source,
		ExternalID:  req.ExternalID,
		ExternalURL: req.ExternalURL,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toIssueResponse(iss))
}

// ---------------------------------------------------------------------------
// GET /projects/{id}/issues
// ---------------------------------------------------------------------------

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	q := r.URL.Query()

	limit := 0
	if v := q.Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}

	uc := listissues.NewListIssues(h.repo)
	resp, err := uc.Execute(r.Context(), listissues.Command{
		ProjectID: projectID,
		Status:    q.Get("status"),
		Priority:  q.Get("priority"),
		Assignee:  q.Get("assignee"),
		Label:     q.Get("label"),
		Search:    q.Get("search"),
		Sort:      q.Get("sort"),
		Cursor:    q.Get("cursor"),
		Limit:     limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]IssueResponse, 0, len(resp.Issues))
	for _, iss := range resp.Issues {
		items = append(items, toIssueResponse(iss))
	}

	httputil.WriteJSON(w, http.StatusOK, ListIssuesResponse{
		Issues:     items,
		NextCursor: resp.NextCursor,
	})
}

// ---------------------------------------------------------------------------
// GET /projects/{id}/issues/{issueId}
// ---------------------------------------------------------------------------

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("issueId")

	uc := getissue.NewGetIssue(h.repo)
	iss, err := uc.Execute(r.Context(), issueID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toIssueResponse(iss))
}

// ---------------------------------------------------------------------------
// PATCH /projects/{id}/issues/{issueId}
// ---------------------------------------------------------------------------

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("issueId")

	var req UpdateIssueRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	uc := updateissue.NewUpdateIssue(h.repo, h.logger)
	iss, err := uc.Execute(r.Context(), updateissue.Command{
		IssueID:     issueID,
		Title:       req.Title,
		Description: req.Description,
		Priority:    req.Priority,
		Labels:      req.Labels,
		Assignee:    req.Assignee,
		DueDate:     req.DueDate,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toIssueResponse(iss))
}

// ---------------------------------------------------------------------------
// POST /projects/{id}/issues/{issueId}/transition
// ---------------------------------------------------------------------------

func (h *Handler) Transition(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("issueId")

	var req TransitionRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if req.Status == "" {
		httputil.WriteError(w, http.StatusBadRequest, "status is required")
		return
	}

	uc := transitionstatus.NewTransitionStatus(h.repo, h.logger)
	if h.eventStore != nil {
		uc.SetEventStore(h.eventStore)
	}
	result, err := uc.Execute(r.Context(), transitionstatus.Command{
		IssueID:   issueID,
		NewStatus: req.Status,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toIssueResponse(result.Issue))
}

// ---------------------------------------------------------------------------
// DELETE /projects/{id}/issues/{issueId}
// ---------------------------------------------------------------------------

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("issueId")

	uc := deleteissue.NewDeleteIssue(h.repo, h.logger)
	uc.SetDB(h.db)
	if err := uc.Execute(r.Context(), issueID); err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// GET /projects/{id}/issues/next
// ---------------------------------------------------------------------------

func (h *Handler) Next(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")

	uc := nextprocessable.NewNextProcessable(h.repo)
	iss, found, err := uc.Execute(r.Context(), projectID)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if !found {
		httputil.WriteJSON(w, http.StatusOK, NextIssueResponse{Issue: nil})
		return
	}

	resp := toIssueResponse(iss)
	httputil.WriteJSON(w, http.StatusOK, NextIssueResponse{Issue: &resp})
}
