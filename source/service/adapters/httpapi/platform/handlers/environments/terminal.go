package environments

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/environment"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

const (
	terminalIdleTimeout = 30 * time.Minute
	terminalMaxLength   = 2 * time.Hour
	terminalPath        = "/_naoki/terminal"
)

type issueTerminalTicketBody struct {
	Service string `json:"service"`
}

func (h *Handler) IssueTerminalTicket(w http.ResponseWriter, r *http.Request) {
	if h.terminals == nil || !h.terminals.Declaration().Supports(ecosystem.CapTerminal) {
		httputil.WriteError(w, http.StatusNotImplemented, "terminal unsupported")
		return
	}
	if h.terminalTickets == nil {
		httputil.WriteError(w, http.StatusServiceUnavailable, "terminal ticket signer unavailable")
		return
	}
	var body issueTerminalTicketBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Service) == "" {
		httputil.WriteError(w, http.StatusBadRequest, "service required")
		return
	}
	body.Service = strings.TrimSpace(body.Service)
	environmentID := r.PathValue("environmentId")
	row, err := h.routing.GetByID(r.Context(), environmentID)
	if err != nil || row == nil {
		httputil.WriteError(w, http.StatusNotFound, "environment not found")
		return
	}
	account, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	if err := h.projectPermission(r, account.ID, row.ProjectID, "project", "update"); err != nil {
		if errors.Is(err, output.ErrForbidden) {
			httputil.WriteError(w, http.StatusForbidden, "forbidden")
		} else {
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}
	if row.Status != environment.StatusRunning {
		httputil.WriteError(w, http.StatusConflict, "environment not running")
		return
	}
	endpoints, err := h.routing.ListEndpoints(r.Context(), environmentID)
	if err != nil {
		httputil.WriteError(w, http.StatusBadGateway, "environment endpoints not ready")
		return
	}
	var selected *environment.Endpoint
	for _, endpoint := range endpoints {
		if endpoint.ContainerName == body.Service && endpoint.ContainerRef != "" && endpoint.ID != "" {
			copy := endpoint
			selected = &copy
			break
		}
	}
	if selected == nil {
		httputil.WriteError(w, http.StatusNotFound, "service not found")
		return
	}
	ticket, err := h.terminalTickets.issue(terminalTicket{
		AccountID: account.ID, EnvironmentID: environmentID, Service: body.Service, ContainerRef: selected.ContainerRef,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "could not issue terminal ticket")
		return
	}
	response := map[string]any{
		"ticket": ticket, "expires_in": int(terminalTicketTTL.Seconds()),
		"url": terminalURL(selected.ID, h.EnvironmentDomain, h.PublicBaseURL),
	}
	ww := w.Header()
	ww.Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusCreated, response)
}

func (p *Proxy) openTerminal(w http.ResponseWriter, r *http.Request, row *environment.Environment, endpoint *environment.Endpoint) {
	if !websocket.IsWebSocketUpgrade(r) {
		httputil.WriteError(w, http.StatusBadRequest, "websocket upgrade required")
		return
	}
	if r.Method != http.MethodGet {
		httputil.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if p.terminalTickets == nil {
		httputil.WriteError(w, http.StatusServiceUnavailable, "terminal ticket signer unavailable")
		return
	}
	columns, err := terminalQueryDimension(r.URL.Query().Get("cols"), 80)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid cols")
		return
	}
	rows, err := terminalQueryDimension(r.URL.Query().Get("rows"), 24)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid rows")
		return
	}
	if row == nil || endpoint == nil {
		httputil.WriteError(w, http.StatusNotFound, "environment endpoint not found")
		return
	}
	ticket, err := p.terminalTickets.consume(
		strings.TrimSpace(r.URL.Query().Get("ticket")),
		row.ID, endpoint.ContainerName, endpoint.ContainerRef,
	)
	if err != nil {
		httputil.WriteError(w, http.StatusUnauthorized, "invalid terminal ticket")
		return
	}
	if row.Status != environment.StatusRunning {
		httputil.WriteError(w, http.StatusConflict, "environment not running")
		return
	}
	if p.terminals == nil || !p.terminals.Declaration().Supports(ecosystem.CapTerminal) {
		httputil.WriteError(w, http.StatusNotImplemented, "terminal unsupported")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), terminalMaxLength)
	defer cancel()
	session, err := p.terminals.Terminal(ctx, ecosystem.UnitRef(ticket.ContainerRef), ecosystem.TerminalOptions{Columns: columns, Rows: rows})
	if err != nil {
		status := http.StatusBadGateway
		if ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
			status = http.StatusNotImplemented
		}
		httputil.WriteError(w, status, err.Error())
		return
	}
	defer session.Close()
	conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(1 << 20)

	p.logger.Log(domainlog.NewInfo("environment terminal opened", domainlog.Fields(
		"account_id", ticket.AccountID,
		"environment_id", row.ID,
		"service", ticket.Service,
	)))
	bridgeTerminal(ctx, conn, session, terminalIdleTimeout)
}

func terminalURL(routeID, environmentDomain, publicBaseURL string) string {
	public, err := url.Parse(envshared.PublicURL(routeID, environmentDomain, publicBaseURL))
	if err != nil {
		return ""
	}
	if public.Scheme == "http" {
		public.Scheme = "ws"
	} else {
		public.Scheme = "wss"
	}
	public.Path = terminalPath
	public.RawPath = ""
	public.RawQuery = ""
	public.Fragment = ""
	return public.String()
}

func bridgeTerminal(ctx context.Context, conn *websocket.Conn, session ecosystem.TerminalSession, idle time.Duration) {
	var lastActivity atomic.Int64
	touch := func() { lastActivity.Store(time.Now().UnixNano()) }
	touch()
	done := make(chan error, 2)
	go func() {
		buffer := make([]byte, 32*1024)
		for {
			n, err := session.Read(buffer)
			if n > 0 {
				touch()
				if writeErr := conn.WriteMessage(websocket.BinaryMessage, buffer[:n]); writeErr != nil {
					done <- writeErr
					return
				}
			}
			if err != nil {
				done <- err
				return
			}
		}
	}()
	go func() {
		for {
			messageType, payload, err := conn.ReadMessage()
			if err != nil {
				done <- err
				return
			}
			touch()
			switch messageType {
			case websocket.BinaryMessage:
				if _, err := session.Write(payload); err != nil {
					done <- err
					return
				}
			case websocket.TextMessage:
				var resize struct {
					Type    string `json:"type"`
					Columns uint16 `json:"cols"`
					Rows    uint16 `json:"rows"`
				}
				if json.Unmarshal(payload, &resize) == nil && resize.Type == "resize" && resize.Columns > 0 && resize.Rows > 0 {
					if err := session.Resize(ctx, resize.Columns, resize.Rows); err != nil {
						done <- err
						return
					}
				}
			}
		}
	}()
	ticker := time.NewTicker(minDuration(time.Minute, idle/2))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			last := time.Unix(0, lastActivity.Load())
			if time.Since(last) >= idle {
				return
			}
		}
	}
}

func terminalQueryDimension(raw string, fallback uint16) (uint16, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || value == 0 {
		return 0, errors.New("invalid terminal dimension")
	}
	return uint16(value), nil
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
