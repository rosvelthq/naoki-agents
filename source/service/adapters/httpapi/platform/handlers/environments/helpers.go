package environments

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
	trackers := di.MustGet[output.TicketTrackerRepository](scope)
	tr, err := trackers.GetByID(r.Context(), t.TicketTrackerID)
	if err != nil {
		return "", err
	}
	if tr == nil {
		return "", fmt.Errorf("tracker not found")
	}
	return tr.ProjectID, nil
}

func (h *Handler) environmentProject(r *http.Request, environmentID string) (any, string, error) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return nil, "", err
	}
	environments := di.MustGet[output.EnvironmentRepository](scope)
	p, err := environments.GetByID(r.Context(), environmentID)
	if err != nil {
		return nil, "", err
	}
	if p == nil {
		return nil, "", fmt.Errorf("not found")
	}
	return p, p.ProjectID, nil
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
			httputil.WriteError(w, http.StatusNotFound, "environment not found")
		} else {
			log.Printf("permission check error: %v", err)
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return true
	}
	return false
}

func (h *Handler) projectPermission(r *http.Request, accountID, projectID, resource, action string) error {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return err
	}
	return di.MustGet[output.PermissionEnforcer](scope).CanInProject(r.Context(), accountID, projectID, resource, action)
}
