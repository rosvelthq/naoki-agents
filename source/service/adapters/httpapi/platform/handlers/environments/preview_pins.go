package environments

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	createpinmsg "naokiagents/service/core/application/usecases/tickets/resources/commentpinmessages/create"
	createpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/create"
	updatepin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/update"
	"naokiagents/service/core/domain/commentpin"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

const previewPinsPath = "/_naoki/pins"

type previewPinAuthor struct {
	AccountID string  `json:"accountId"`
	Name      string  `json:"name"`
	AvatarURL *string `json:"avatarUrl,omitempty"`
}

// PreviewPinOperations is wired by the presentation composition root. Its
// functions receive the already scoped request, keeping this HTTP adapter from
// resolving application dependencies itself.
type PreviewPinOperations struct {
	Repository    func(*http.Request) (output.CommentPinRepository, error)
	Create        func(*http.Request, createpin.Command) (createpin.Response, error)
	CreateMessage func(*http.Request, createpinmsg.Command) (createpinmsg.Response, error)
	Update        func(*http.Request, updatepin.Command) (updatepin.Response, error)
	CanInProject  func(*http.Request, string, string, string, string) error
}

type previewPinMessage struct {
	ID        string           `json:"id"`
	Text      string           `json:"text"`
	CreatedAt time.Time        `json:"createdAt"`
	Author    previewPinAuthor `json:"author"`
}

type previewPin struct {
	ID        string              `json:"id"`
	Route     string              `json:"route"`
	Endpoint  *string             `json:"endpoint"`
	Context   *commentpin.Context `json:"context"`
	Selector  string              `json:"selector"`
	Label     string              `json:"label"`
	AnchorX   float64             `json:"anchorX"`
	AnchorY   float64             `json:"anchorY"`
	PageX     float64             `json:"pageX"`
	PageY     float64             `json:"pageY"`
	Resolved  bool                `json:"resolved"`
	CreatedAt time.Time           `json:"createdAt"`
	Messages  []previewPinMessage `json:"messages"`
}

type previewPinsResponse struct {
	Me       previewPinAuthor `json:"me"`
	Endpoint string           `json:"endpoint"`
	Pins     []previewPin     `json:"pins"`
}

type createPreviewPinRequest struct {
	Route    string              `json:"route"`
	Context  *commentpin.Context `json:"context,omitempty"`
	Selector string              `json:"selector"`
	Label    string              `json:"label"`
	AnchorX  float64             `json:"anchorX"`
	AnchorY  float64             `json:"anchorY"`
	PageX    float64             `json:"pageX"`
	PageY    float64             `json:"pageY"`
	Message  string              `json:"message"`
}

type createPreviewPinMessageRequest struct {
	Text string `json:"text"`
}

type updatePreviewPinRequest struct {
	Resolved bool `json:"resolved"`
}

func isPreviewPinsPath(path string) bool {
	return path == previewPinsPath || strings.HasPrefix(path, previewPinsPath+"/")
}

func previewEndpointKey(endpoint *environment.Endpoint) string {
	if endpoint == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d", endpoint.ContainerName, endpoint.ContainerPort)
}

// servePreviewPins is deliberately called only from Proxy.Wrap after the host
// resolved to an environment and the preview session token verified.
func (p *Proxy) servePreviewPins(w http.ResponseWriter, r *http.Request, row *environment.Environment, endpoint *environment.Endpoint) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	r, ok = p.enforceEnvironmentRead(w, r, acct.ID, row)
	if !ok {
		return
	}
	if !previewToolsFromCtx(r.Context()) {
		httputil.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Header.Get("X-Naoki-Agent") != "1" {
		httputil.WriteError(w, http.StatusForbidden, "X-Naoki-Agent header required")
		return
	}
	if site := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); site != "" && site != "same-origin" {
		httputil.WriteError(w, http.StatusForbidden, "cross-site request denied")
		return
	}
	if row.TicketID == "" {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}

	key := previewEndpointKey(endpoint)
	if key == "" {
		httputil.WriteError(w, http.StatusNotFound, "endpoint not found")
		return
	}

	switch {
	case r.URL.Path == previewPinsPath && r.Method == http.MethodGet:
		p.listPreviewPins(w, r, row, acct.ID, key)
	case r.URL.Path == previewPinsPath && r.Method == http.MethodPost:
		p.createPreviewPin(w, r, row, acct.ID, key)
	case strings.HasSuffix(r.URL.Path, "/messages") && r.Method == http.MethodPost:
		p.createPreviewPinMessage(w, r, row, acct.ID)
	case r.Method == http.MethodPatch:
		p.updatePreviewPin(w, r, row, acct.ID)
	default:
		httputil.WriteError(w, http.StatusNotFound, "not found")
	}
}

func (p *Proxy) listPreviewPins(w http.ResponseWriter, r *http.Request, row *environment.Environment, accountID, endpoint string) {
	if !p.allowPreviewPinAction(w, r, row, accountID, "read") {
		return
	}
	route := strings.TrimSpace(r.URL.Query().Get("route"))
	if route == "" {
		httputil.WriteError(w, http.StatusBadRequest, "route is required")
		return
	}
	repo, err := p.previewPinRepository(r)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "comment pins unavailable")
		return
	}
	pins, _, err := repo.ListCommentPins(r.Context(), row.TicketID, 0, 0)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "list comment pins")
		return
	}
	filtered := make([]commentpin.Pin, 0, len(pins))
	for _, pin := range pins {
		if pin.Route == route && (pin.Endpoint == nil || *pin.Endpoint == endpoint) {
			filtered = append(filtered, pin)
		}
	}
	authors := p.previewPinAuthors(r, filtered, accountID)
	httputil.WriteJSON(w, http.StatusOK, previewPinsResponse{
		Me:       authors[accountID],
		Endpoint: endpoint,
		Pins:     previewPinDTOs(filtered, authors),
	})
}

func (p *Proxy) createPreviewPin(w http.ResponseWriter, r *http.Request, row *environment.Environment, accountID, endpoint string) {
	if !p.allowPreviewPinAction(w, r, row, accountID, "update") {
		return
	}
	var req createPreviewPinRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Selector == "" || req.Message == "" {
		httputil.WriteError(w, http.StatusBadRequest, "selector and message are required")
		return
	}
	if p.cfg.PreviewPins.Create == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "comment pins unavailable")
		return
	}
	resp, err := p.cfg.PreviewPins.Create(r, createpin.Command{
		AccountID: accountID, TicketID: row.TicketID, Route: req.Route, Endpoint: &endpoint,
		Context:  req.Context,
		Selector: req.Selector, Label: req.Label, AnchorX: req.AnchorX, AnchorY: req.AnchorY,
		PageX: req.PageX, PageY: req.PageY, FirstMessage: req.Message,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	p.writePreviewPin(w, r, resp.ID, accountID, http.StatusCreated)
}

func (p *Proxy) createPreviewPinMessage(w http.ResponseWriter, r *http.Request, row *environment.Environment, accountID string) {
	if !p.allowPreviewPinAction(w, r, row, accountID, "update") {
		return
	}
	pinID, ok := previewPinID(r.URL.Path, "/messages")
	if !ok {
		httputil.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if _, ok := p.previewPinForTicket(w, r, row.TicketID, pinID); !ok {
		return
	}
	var req createPreviewPinMessageRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Text == "" {
		httputil.WriteError(w, http.StatusBadRequest, "text is required")
		return
	}
	if p.cfg.PreviewPins.CreateMessage == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "comment pins unavailable")
		return
	}
	resp, err := p.cfg.PreviewPins.CreateMessage(r, createpinmsg.Command{AccountID: accountID, PinID: pinID, Text: req.Text})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	pin, ok := p.previewPinForTicket(w, r, row.TicketID, pinID)
	if !ok {
		return
	}
	authors := p.previewPinAuthors(r, []commentpin.Pin{*pin}, accountID)
	for _, message := range pin.Messages {
		if message.ID == resp.ID {
			httputil.WriteJSON(w, http.StatusCreated, previewPinMessageDTO(message, authors))
			return
		}
	}
	httputil.WriteError(w, http.StatusInternalServerError, "created comment pin message not found")
}

func (p *Proxy) updatePreviewPin(w http.ResponseWriter, r *http.Request, row *environment.Environment, accountID string) {
	if !p.allowPreviewPinAction(w, r, row, accountID, "update") {
		return
	}
	pinID, ok := previewPinID(r.URL.Path, "")
	if !ok {
		httputil.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if _, ok := p.previewPinForTicket(w, r, row.TicketID, pinID); !ok {
		return
	}
	var req updatePreviewPinRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if p.cfg.PreviewPins.Update == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "comment pins unavailable")
		return
	}
	if _, err := p.cfg.PreviewPins.Update(r, updatepin.Command{PinID: pinID, Resolved: req.Resolved}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	p.writePreviewPin(w, r, pinID, accountID, http.StatusOK)
}

func (p *Proxy) writePreviewPin(w http.ResponseWriter, r *http.Request, pinID, accountID string, status int) {
	pin, ok := p.previewPinForTicket(w, r, "", pinID)
	if !ok {
		return
	}
	authors := p.previewPinAuthors(r, []commentpin.Pin{*pin}, accountID)
	httputil.WriteJSON(w, status, previewPinDTO(*pin, authors))
}

func (p *Proxy) previewPinForTicket(w http.ResponseWriter, r *http.Request, ticketID, pinID string) (*commentpin.Pin, bool) {
	repo, err := p.previewPinRepository(r)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "comment pins unavailable")
		return nil, false
	}
	pin, err := repo.GetCommentPinByID(r.Context(), pinID)
	if err != nil || pin == nil || (ticketID != "" && pin.TicketID != ticketID) {
		httputil.WriteError(w, http.StatusNotFound, "comment pin not found")
		return nil, false
	}
	return pin, true
}

func (p *Proxy) previewPinRepository(r *http.Request) (output.CommentPinRepository, error) {
	if p.cfg.PreviewPins.Repository == nil {
		return nil, fmt.Errorf("preview pin repository is not configured")
	}
	return p.cfg.PreviewPins.Repository(r)
}

func (p *Proxy) allowPreviewPinAction(w http.ResponseWriter, r *http.Request, row *environment.Environment, accountID, action string) bool {
	if p.cfg.PreviewPins.CanInProject == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "comment pins unavailable")
		return false
	}
	if err := p.cfg.PreviewPins.CanInProject(r, accountID, row.ProjectID, "tickets", action); err != nil {
		httputil.WriteError(w, http.StatusForbidden, "forbidden")
		return false
	}
	return true
}

func previewPinID(path, suffix string) (string, bool) {
	trimmed := strings.TrimPrefix(path, previewPinsPath+"/")
	if suffix != "" {
		if !strings.HasSuffix(trimmed, suffix) {
			return "", false
		}
		trimmed = strings.TrimSuffix(trimmed, suffix)
	}
	if trimmed == "" || strings.Contains(trimmed, "/") {
		return "", false
	}
	return trimmed, true
}

func (p *Proxy) previewPinAuthors(r *http.Request, pins []commentpin.Pin, me string) map[string]previewPinAuthor {
	ids := map[string]bool{me: true}
	for _, pin := range pins {
		if pin.CreatedBy != nil && *pin.CreatedBy != "" {
			ids[*pin.CreatedBy] = true
		}
		for _, message := range pin.Messages {
			if message.CreatedBy != nil && *message.CreatedBy != "" {
				ids[*message.CreatedBy] = true
			}
		}
	}
	accountIDs := make([]string, 0, len(ids))
	for id := range ids {
		if id != "" {
			accountIDs = append(accountIDs, id)
		}
	}
	emails := map[string]string{}
	if p.cfg.Accounts != nil {
		if resolved, err := p.cfg.Accounts.GetEmailsByAccountIDs(r.Context(), accountIDs); err == nil {
			emails = resolved
		}
	}
	avatarURLs := map[string]string{}
	if p.cfg.AvatarURLs != nil {
		if resolved, err := p.cfg.AvatarURLs(r.Context(), accountIDs); err == nil {
			avatarURLs = resolved
		}
	}
	out := make(map[string]previewPinAuthor, len(accountIDs))
	for _, id := range accountIDs {
		name := emails[id]
		if name == "" {
			name = id
		}
		author := previewPinAuthor{AccountID: id, Name: name}
		if avatarURL := avatarURLs[id]; avatarURL != "" {
			author.AvatarURL = &avatarURL
		}
		out[id] = author
	}
	return out
}

func previewPinDTOs(pins []commentpin.Pin, authors map[string]previewPinAuthor) []previewPin {
	out := make([]previewPin, len(pins))
	for i, pin := range pins {
		out[i] = previewPinDTO(pin, authors)
	}
	return out
}

func previewPinDTO(pin commentpin.Pin, authors map[string]previewPinAuthor) previewPin {
	messages := make([]previewPinMessage, len(pin.Messages))
	for i, message := range pin.Messages {
		messages[i] = previewPinMessageDTO(message, authors)
	}
	return previewPin{ID: pin.ID, Route: pin.Route, Endpoint: pin.Endpoint, Context: pin.Context, Selector: pin.Selector, Label: pin.Label,
		AnchorX: pin.AnchorX, AnchorY: pin.AnchorY, PageX: pin.PageX, PageY: pin.PageY,
		Resolved: pin.Resolved, CreatedAt: pin.CreatedAt, Messages: messages}
}

func previewPinMessageDTO(message commentpin.Message, authors map[string]previewPinAuthor) previewPinMessage {
	var author previewPinAuthor
	if message.CreatedBy != nil {
		author = authors[*message.CreatedBy]
	}
	return previewPinMessage{ID: message.ID, Text: message.Text, CreatedAt: message.CreatedAt, Author: author}
}
