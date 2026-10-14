package environments

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	envshared "naokiagents/service/core/application/library/environments"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	createenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/create"
	destroyenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/destroy"
	getenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/get"
	listenvironments "naokiagents/service/core/application/usecases/orchestrator/resources/environments/list"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/ecosystem"
)

type Handler struct {
	EnvironmentDomain string
	PublicBaseURL     string
	auth              output.AuthProvider
	container         *di.Container
	routing           output.EnvironmentRoutingReader
	terminals         terminalEcosystems
	terminalTickets   *terminalTicketStore
	logger            output.Logger
}

func NewHandler(cfg ProxyConfig, publicBaseURL string, auth output.AuthProvider, container *di.Container, routing output.EnvironmentRoutingReader) *Handler {
	return &Handler{
		EnvironmentDomain: cfg.EnvironmentDomain,
		PublicBaseURL:     publicBaseURL,
		auth:              auth,
		container:         container,
		routing:           routing,
		logger:            output.Discard,
	}
}

type terminalEcosystems interface {
	Declaration() ecosystem.Declaration
	Terminal(context.Context, ecosystem.UnitRef, ecosystem.TerminalOptions) (ecosystem.TerminalSession, error)
}

// WithTerminal wires the optional terminal capability at the composition root.
func (h *Handler) WithTerminal(terminals terminalEcosystems, logger output.Logger, sessionSecret string) *Handler {
	h.terminals = terminals
	h.terminalTickets, _ = newTerminalTicketStore(sessionSecret, time.Now)
	if logger != nil {
		h.logger = logger
	}
	return h
}

type createEnvironmentBody struct {
	TicketID string `json:"ticket_id"`
}

type rebootEnvironmentBody struct {
	Mode string `json:"mode"`
}

func (h *Handler) CreateEnvironment(w http.ResponseWriter, r *http.Request) {
	var body createEnvironmentBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	projectID, err := h.projectIDByTicket(r, body.TicketID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "environment", "create") {
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*createenvironment.UseCase](scope)
	resp, err := uc.Execute(r.Context(), createenvironment.Command{TicketID: body.TicketID, CreatedBy: h.accountID(r)})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	status := http.StatusCreated
	if resp.Status == "PREPARING" {
		status = http.StatusAccepted
	}
	httputil.WriteJSON(w, status, mapEnvironment(resp))
}

func (h *Handler) ListEnvironments(w http.ResponseWriter, r *http.Request) {
	ticketID := r.URL.Query().Get("ticket_id")
	projectID := r.URL.Query().Get("project_id")
	if ticketID != "" {
		pid, err := h.projectIDByTicket(r, ticketID)
		if err != nil {
			httputil.WriteError(w, http.StatusNotFound, "ticket not found")
			return
		}
		if h.forbid(w, r, pid, "environment", "read") {
			return
		}
	} else if projectID != "" {
		if h.forbid(w, r, projectID, "environment", "read") {
			return
		}
	} else {
		httputil.WriteError(w, http.StatusBadRequest, "ticket_id or project_id required")
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	offset, limit := httputil.PaginationFromRequest(r)
	uc := di.MustGet[*listenvironments.UseCase](scope)
	resp, err := uc.Execute(r.Context(), listenvironments.Command{
		TicketID: ticketID, ProjectID: projectID, Offset: offset, Limit: limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	items := make([]map[string]any, len(resp.Items))
	for i, it := range resp.Items {
		items[i] = mapListItem(it)
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[map[string]any]{
		Offset: offset, Limit: limit, Total: resp.Total, Items: items,
	})
}

func (h *Handler) GetEnvironment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("environmentId")
	_, projectID, err := h.environmentProject(r, id)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "environment not found")
		return
	}
	if h.forbid(w, r, projectID, "environment", "read") {
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*getenvironment.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getenvironment.Command{EnvironmentID: id})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, mapGet(resp))
}

func (h *Handler) RebootEnvironment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("environmentId")
	_, projectID, err := h.environmentProject(r, id)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "environment not found")
		return
	}
	if h.forbid(w, r, projectID, "environment", "create") {
		return
	}
	var body rebootEnvironmentBody
	_ = json.NewDecoder(r.Body).Decode(&body)
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*rebootenvironment.UseCase](scope)
	resp, err := uc.Execute(r.Context(), rebootenvironment.Command{
		EnvironmentID: id, Mode: rebootenvironment.Mode(body.Mode), CreatedBy: h.accountID(r),
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, mapReboot(resp))
}

func (h *Handler) DestroyEnvironment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("environmentId")
	_, projectID, err := h.environmentProject(r, id)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "environment not found")
		return
	}
	if h.forbid(w, r, projectID, "environment", "delete") {
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*destroyenvironment.UseCase](scope)
	resp, err := uc.Execute(r.Context(), destroyenvironment.Command{EnvironmentID: id})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Accepted, not done: the teardown worker owns the provider wait.
	httputil.WriteJSON(w, http.StatusAccepted, resp)
}

func (h *Handler) OpenEnvironment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("environmentId")
	token := bearerTokenFromRequest(r)
	if token == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "missing access token")
		return
	}
	acct, err := h.auth.ValidateToken(r.Context(), token)
	if err != nil {
		httputil.WriteError(w, http.StatusUnauthorized, "invalid token")
		return
	}

	row, err := h.lookupEnvironmentRow(r.Context(), id)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "environment not found")
		return
	}

	// RBAC before any operational state: callers without environment:read must
	// not be able to distinguish "exists but not running" from "not found".
	// Scope lifetime is owned by middleware.Scope; we only bind the org.
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "missing request scope")
		return
	}
	di.MustGet[input.ScopeContext](scope).SetOrganizationID(row.organizationID)
	ctx := authctx.WithAccount(r.Context(), acct)
	ctx = currentorganization.WithContextOrganizationID(ctx, row.organizationID)
	r = r.WithContext(ctx)
	if h.forbid(w, r, row.projectID, "environment", "read") {
		return
	}
	if row.status != string(environment.StatusRunning) {
		httputil.WriteError(w, http.StatusBadGateway, "environment not running")
		return
	}

	if err := r.ParseForm(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid form")
		return
	}
	slug := strings.TrimSpace(r.FormValue("slug"))
	if slug == "" {
		slug = strings.TrimSpace(r.FormValue("container_name"))
	}
	hostPort := 0
	if raw := strings.TrimSpace(r.FormValue("host_port")); raw != "" {
		var err error
		hostPort, err = strconv.Atoi(raw)
		if err != nil || hostPort <= 0 {
			httputil.WriteError(w, http.StatusBadRequest, "invalid host_port")
			return
		}
	}

	endpoints, err := h.listEnvironmentEndpoints(r.Context(), id)
	if err != nil || len(endpoints) == 0 {
		httputil.WriteError(w, http.StatusBadGateway, "environment endpoints not ready")
		return
	}
	var (
		endpoint environment.Endpoint
		ok       bool
	)
	if slug != "" || hostPort > 0 {
		endpoint, ok, err = h.lookupEnvironmentEndpoint(r.Context(), id, slug, hostPort)
		if err != nil || !ok {
			httputil.WriteError(w, http.StatusBadGateway, "environment endpoints not ready")
			return
		}
	} else {
		endpoint, ok = envshared.PickEntryEndpoint(endpoints)
		if !ok {
			httputil.WriteError(w, http.StatusBadGateway, "environment endpoints not ready")
			return
		}
	}
	redirect := "/"
	if raw := strings.TrimSpace(r.FormValue("redirect")); raw != "" {
		if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
			httputil.WriteError(w, http.StatusBadRequest, "invalid redirect")
			return
		}
		redirect = raw
	}
	var entrySessionURL string
	for _, ep := range endpoints {
		if ep.ID == endpoint.ID {
			entrySessionURL = envshared.SessionURL(ep.ID, h.EnvironmentDomain, h.PublicBaseURL)
			break
		}
	}
	if entrySessionURL == "" {
		entrySessionURL = envshared.SessionURL(endpoint.ID, h.EnvironmentDomain, h.PublicBaseURL)
	}
	// Bootstrap: top-level POST to entry /_naoki/session (sets entry cookie), which
	// returns HTML that iframe-POSTs sibling sessions while top-level is already the
	// entry host — required so CHIPS Partitioned cookies land in the tab's partition
	// (Open in tab). Workbench iframe embed keeps top-level=workbench and still works.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// tools=1: the client asks for the preview agent (web previews only, never
	// desktop/terminal ports — endpoints carry no kind the proxy could check).
	previewTools := strings.TrimSpace(r.FormValue("tools")) == "1"
	_, _ = w.Write([]byte(renderOpenEnvironmentHTML(entrySessionURL, token, redirect, previewTools)))
}

type environmentRow struct {
	organizationID string
	projectID      string
	status         string
}

func (h *Handler) lookupEnvironmentRow(ctx context.Context, id string) (*environmentRow, error) {
	if h.routing == nil {
		return nil, errEnvironmentNotFound
	}
	p, err := h.routing.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errEnvironmentNotFound
	}
	return &environmentRow{
		organizationID: p.OrganizationID,
		projectID:      p.ProjectID,
		status:         string(p.Status),
	}, nil
}

var errEnvironmentNotFound = fmt.Errorf("environment not found")

func (h *Handler) lookupEntryEndpoint(ctx context.Context, environmentID string) (environment.Endpoint, bool, error) {
	return h.lookupEnvironmentEndpoint(ctx, environmentID, "", 0)
}

func (h *Handler) lookupEnvironmentEndpoint(ctx context.Context, environmentID, slug string, hostPort int) (environment.Endpoint, bool, error) {
	endpoints, err := h.listEnvironmentEndpoints(ctx, environmentID)
	if err != nil {
		return environment.Endpoint{}, false, err
	}
	if slug != "" {
		for _, ep := range endpoints {
			if ep.ContainerName == slug || ep.ID == slug {
				return ep, true, nil
			}
		}
		return environment.Endpoint{}, false, nil
	}
	if hostPort > 0 {
		for _, ep := range endpoints {
			if ep.HostPort == hostPort {
				return ep, true, nil
			}
		}
		return environment.Endpoint{}, false, nil
	}
	ep, ok := envshared.PickEntryEndpoint(endpoints)
	return ep, ok, nil
}

func (h *Handler) listEnvironmentEndpoints(ctx context.Context, environmentID string) ([]environment.Endpoint, error) {
	if h.routing == nil {
		return nil, errEnvironmentNotFound
	}
	return h.routing.ListEndpoints(ctx, environmentID)
}

func bearerTokenFromRequest(r *http.Request) string {
	if err := r.ParseForm(); err == nil {
		if token := strings.TrimSpace(r.FormValue("access_token")); token != "" {
			return token
		}
	}
	if token := strings.TrimSpace(r.URL.Query().Get("access_token")); token != "" {
		return token
	}
	header := r.Header.Get("Authorization")
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	return ""
}

func mapEnvironment(r createenvironment.Response) map[string]any {
	return map[string]any{
		"id": r.ID, "ticket_id": r.TicketID, "project_id": r.ProjectID,
		"status": r.Status, "url": r.URL, "endpoints": mapEndpointViews(r.Endpoints),
		"app_status": r.AppStatus, "app_error": r.AppError,
		"expires_at": r.ExpiresAt, "created_at": r.CreatedAt,
	}
}

func mapGet(r getenvironment.Response) map[string]any {
	out := map[string]any{
		"id": r.ID, "ticket_id": r.TicketID, "project_id": r.ProjectID,
		"status": r.Status, "url": r.URL, "endpoints": mapEndpointViews(r.Endpoints),
		"app_status": r.AppStatus, "app_error": r.AppError,
		"expires_at": r.ExpiresAt,
		"created_at": r.CreatedAt, "updated_at": r.UpdatedAt,
	}
	if r.Phase != "" {
		out["phase"] = r.Phase
	}
	if r.LastError != "" {
		out["last_error"] = r.LastError
		out["error_summary"] = envshared.UserErrorSummary(r.LastError)
	}
	return out
}

func mapListItem(it listenvironments.EnvironmentItem) map[string]any {
	out := map[string]any{
		"id": it.ID, "ticket_id": it.TicketID, "project_id": it.ProjectID,
		"status": it.Status, "url": it.URL, "endpoints": mapEndpointViews(it.Endpoints),
		"app_status": it.AppStatus, "app_error": it.AppError,
		"expires_at": it.ExpiresAt, "created_at": it.CreatedAt,
	}
	if it.Phase != "" {
		out["phase"] = it.Phase
	}
	if it.LastError != "" {
		out["last_error"] = it.LastError
		out["error_summary"] = envshared.UserErrorSummary(it.LastError)
	}
	return out
}

func mapReboot(r rebootenvironment.Response) map[string]any {
	return map[string]any{
		"id": r.ID, "status": r.Status, "app_status": r.AppStatus, "app_error": r.AppError, "url": r.URL,
		"endpoints": mapEndpointViews(r.Endpoints), "updated_at": r.UpdatedAt,
	}
}

func mapEndpointViews(views []envshared.EndpointView) []map[string]any {
	out := make([]map[string]any, len(views))
	for i, v := range views {
		out[i] = map[string]any{
			"container_name": v.ContainerName,
			"port":           v.Port,
			"container_port": v.ContainerPort,
			"url":            v.URL,
			"is_entry":       v.IsEntry,
		}
	}
	return out
}

func (h *Handler) accountID(r *http.Request) string {
	acct, _ := authctx.AccountFromContext(r.Context())
	return acct.ID
}
