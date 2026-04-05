package issues

import (
	"encoding/json"
	"net/http"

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
	Repo   output.InternalIssueRepository
	Logger output.Logger
}

// Handler implements all issue-scoped HTTP endpoints.
type Handler struct {
	repo   output.InternalIssueRepository
	logger output.Logger
}

// NewHandler creates a Handler from the given configuration.
func NewHandler(cfg Config) *Handler {
	logger := cfg.Logger
	if logger == nil {
		logger = &nopLogger{}
	}
	return &Handler{
		repo:   cfg.Repo,
		logger: logger,
	}
}

// ---------------------------------------------------------------------------
// POST /projects/{id}/issues — create or list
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
// POST /projects/{id}/issues/list
// ---------------------------------------------------------------------------

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")

	var req ListIssuesRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	uc := listissues.NewListIssues(h.repo)
	resp, err := uc.Execute(r.Context(), listissues.Command{
		ProjectID: projectID,
		Status:    req.Status,
		Priority:  req.Priority,
		Assignee:  req.Assignee,
		Label:     req.Label,
		Search:    req.Search,
		Sort:      req.Sort,
		Cursor:    req.Cursor,
		Limit:     req.Limit,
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
// POST /projects/{id}/issues/{issueId}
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
// POST /projects/{id}/issues/{issueId}/update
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
// POST /projects/{id}/issues/{issueId}/delete
// ---------------------------------------------------------------------------

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("issueId")

	uc := deleteissue.NewDeleteIssue(h.repo, h.logger)
	if err := uc.Execute(r.Context(), issueID); err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// POST /projects/{id}/issues/next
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
