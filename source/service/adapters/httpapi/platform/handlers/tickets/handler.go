package tickets

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

func (h *Handler) accountID(r *http.Request) string {
	acct, _ := authctx.AccountFromContext(r.Context())
	return acct.ID
}

func (h *Handler) projectIDByTracker(r *http.Request, trackerID string) (string, error) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return "", fmt.Errorf("missing org scope")
	}
	trackers := di.MustGet[output.TicketTrackerRepository](scope)
	t, err := trackers.GetByID(r.Context(), trackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if t == nil {
		return "", fmt.Errorf("tracker not found: %s", trackerID)
	}
	return t.ProjectID, nil
}

func (h *Handler) projectIDByTicket(r *http.Request, ticketID string) (string, error) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return "", fmt.Errorf("missing org scope")
	}
	tickets := di.MustGet[output.TicketRepository](scope)
	t, err := tickets.GetByID(r.Context(), ticketID)
	if err != nil {
		return "", fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return "", fmt.Errorf("ticket not found: %s", ticketID)
	}
	return h.projectIDByTracker(r, t.TicketTrackerID)
}

func (h *Handler) projectIDByThread(r *http.Request, threadID string) (string, error) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return "", fmt.Errorf("missing org scope")
	}
	tickets := di.MustGet[output.TicketRepository](scope)
	th, err := tickets.GetThreadByID(r.Context(), threadID)
	if err != nil {
		return "", fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return "", fmt.Errorf("thread not found: %s", threadID)
	}
	return h.projectIDByTicket(r, th.TicketID)
}

func (h *Handler) projectIDByCommentPin(r *http.Request, pinID string) (string, error) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return "", fmt.Errorf("missing org scope")
	}
	pins := di.MustGet[output.CommentPinRepository](scope)
	pin, err := pins.GetCommentPinByID(r.Context(), pinID)
	if err != nil {
		return "", fmt.Errorf("get comment pin: %w", err)
	}
	if pin == nil {
		return "", fmt.Errorf("comment pin not found: %s", pinID)
	}
	return h.projectIDByTicket(r, pin.TicketID)
}

func (h *Handler) forbid(w http.ResponseWriter, r *http.Request, projectID, resource, action string) bool {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return true
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return true
	}
	enf := di.MustGet[output.PermissionEnforcer](scope)
	if err := enf.CanInProject(r.Context(), acct.ID, projectID, resource, action); err != nil {
		if errors.Is(err, output.ErrForbidden) {
			httputil.WriteError(w, http.StatusForbidden, "forbidden")
		} else {
			log.Printf("permission check error: %v", err)
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return true
	}
	return false
}
