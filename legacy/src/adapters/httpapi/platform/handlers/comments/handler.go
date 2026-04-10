package comments

import (
	"encoding/json"
	"net/http"
	"strconv"

	addcomment "naokiagents/core/application/usecases/issues/addcomment"
	getcomment "naokiagents/core/application/usecases/issues/getcomment"
	listcomments "naokiagents/core/application/usecases/issues/listcomments"
	"naokiagents/core/ports/output"

	"naokiagents/adapters/httpapi/platform/internal/httputil"
)

// Config carries the dependencies the comments handler needs.
type Config struct {
	CommentRepo output.IssueCommentRepository
	IssueRepo   output.InternalIssueRepository
	EventStore  output.IssueEventStore
	Logger      output.Logger
}

// Handler implements all comment-scoped HTTP endpoints.
type Handler struct {
	commentRepo output.IssueCommentRepository
	issueRepo   output.InternalIssueRepository
	eventStore  output.IssueEventStore
	logger      output.Logger
}

// NewHandler creates a Handler from the given configuration.
func NewHandler(cfg Config) *Handler {
	logger := cfg.Logger
	if logger == nil {
		logger = &nopLogger{}
	}
	return &Handler{
		commentRepo: cfg.CommentRepo,
		issueRepo:   cfg.IssueRepo,
		eventStore:  cfg.EventStore,
		logger:      logger,
	}
}

// ---------------------------------------------------------------------------
// POST /projects/{id}/issues/{issueId}/comments
// ---------------------------------------------------------------------------

func (h *Handler) Add(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("issueId")

	var req AddCommentRequest
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
			return
		}
	}

	if req.Body == "" {
		httputil.WriteError(w, http.StatusBadRequest, "body is required")
		return
	}

	uc := addcomment.NewAddComment(h.commentRepo, h.issueRepo, h.logger)
	if h.eventStore != nil {
		uc.SetEventStore(h.eventStore)
	}
	c, err := uc.Execute(r.Context(), addcomment.Command{
		IssueID:  issueID,
		ParentID: req.ParentID,
		Author:   req.Author,
		Role:     req.Role,
		Kind:     req.Kind,
		Body:     req.Body,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toCommentResponse(c))
}

// ---------------------------------------------------------------------------
// GET /projects/{id}/issues/{issueId}/comments
// ---------------------------------------------------------------------------

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("issueId")
	q := r.URL.Query()

	limit := 0
	if v := q.Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}

	uc := listcomments.NewListComments(h.commentRepo)
	resp, err := uc.Execute(r.Context(), listcomments.Command{
		IssueID: issueID,
		Kind:    q.Get("kind"),
		Role:    q.Get("role"),
		Since:   q.Get("since"),
		Cursor:  q.Get("cursor"),
		Limit:   limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]CommentResponse, 0, len(resp.Comments))
	for _, c := range resp.Comments {
		items = append(items, toCommentResponse(c))
	}

	httputil.WriteJSON(w, http.StatusOK, ListCommentsResponse{
		Comments:   items,
		NextCursor: resp.NextCursor,
	})
}

// ---------------------------------------------------------------------------
// GET /projects/{id}/issues/{issueId}/comments/{commentId}
// ---------------------------------------------------------------------------

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	commentID := r.PathValue("commentId")

	uc := getcomment.NewGetComment(h.commentRepo)
	c, err := uc.Execute(r.Context(), commentID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toCommentResponse(c))
}

// ---------------------------------------------------------------------------
// GET /projects/{id}/issues/{issueId}/comments/{commentId}/replies
// ---------------------------------------------------------------------------

func (h *Handler) Replies(w http.ResponseWriter, r *http.Request) {
	commentID := r.PathValue("commentId")
	q := r.URL.Query()

	limit := 0
	if v := q.Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}

	uc := listcomments.NewListComments(h.commentRepo)
	resp, err := uc.ExecuteReplies(r.Context(), commentID, listcomments.Command{
		Kind:   q.Get("kind"),
		Role:   q.Get("role"),
		Since:  q.Get("since"),
		Cursor: q.Get("cursor"),
		Limit:  limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]CommentResponse, 0, len(resp.Comments))
	for _, c := range resp.Comments {
		items = append(items, toCommentResponse(c))
	}

	httputil.WriteJSON(w, http.StatusOK, ListCommentsResponse{
		Comments:   items,
		NextCursor: resp.NextCursor,
	})
}
