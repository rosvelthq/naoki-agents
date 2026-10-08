package environments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	broadcast "naokiagents/service/core/application/library/broadcast"
	envshared "naokiagents/service/core/application/library/environments"
	createpinmsg "naokiagents/service/core/application/usecases/tickets/resources/commentpinmessages/create"
	createpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/create"
	updatepin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/update"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/commentpin"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

type memoryCommentPins struct {
	pins    map[string]commentpin.Pin
	nextPin int
	nextMsg int
}

func (m *memoryCommentPins) CreateCommentPin(_ context.Context, pin commentpin.Pin) (string, time.Time, error) {
	m.nextPin++
	pin.ID = "pin-" + strconv.Itoa(m.nextPin)
	pin.CreatedAt = time.Unix(int64(m.nextPin), 0).UTC()
	for i := range pin.Messages {
		m.nextMsg++
		pin.Messages[i].ID = "message-" + strconv.Itoa(m.nextMsg)
		pin.Messages[i].PinID = pin.ID
		pin.Messages[i].CreatedAt = pin.CreatedAt
	}
	m.pins[pin.ID] = pin
	return pin.ID, pin.CreatedAt, nil
}

func (m *memoryCommentPins) GetCommentPinByID(_ context.Context, id string) (*commentpin.Pin, error) {
	pin, ok := m.pins[id]
	if !ok {
		return nil, nil
	}
	return &pin, nil
}

func (m *memoryCommentPins) ListCommentPins(_ context.Context, ticketID string, _, _ int) ([]commentpin.Pin, int, error) {
	items := make([]commentpin.Pin, 0, len(m.pins))
	for _, pin := range m.pins {
		if pin.TicketID == ticketID {
			items = append(items, pin)
		}
	}
	return items, len(items), nil
}

func (m *memoryCommentPins) SetCommentPinResolved(_ context.Context, id string, resolved bool) error {
	pin, ok := m.pins[id]
	if !ok {
		return commentpin.ErrPinNotFound
	}
	pin.Resolved = resolved
	m.pins[id] = pin
	return nil
}

func (m *memoryCommentPins) DeleteCommentPin(context.Context, string) error { return nil }

func (m *memoryCommentPins) CreateCommentPinMessage(_ context.Context, message commentpin.Message) (string, time.Time, error) {
	pin, ok := m.pins[message.PinID]
	if !ok {
		return "", time.Time{}, commentpin.ErrPinNotFound
	}
	m.nextMsg++
	message.ID = "message-" + strconv.Itoa(m.nextMsg)
	message.CreatedAt = time.Unix(int64(m.nextMsg), 0).UTC()
	pin.Messages = append(pin.Messages, message)
	m.pins[pin.ID] = pin
	return message.ID, message.CreatedAt, nil
}

var _ output.CommentPinRepository = (*memoryCommentPins)(nil)

type previewPinAccounts struct{}

func (previewPinAccounts) Create(context.Context, auth.Account) error { return nil }

func (previewPinAccounts) Exists(context.Context, string) (bool, error) { return true, nil }

func (previewPinAccounts) GetEmailsByAccountIDs(_ context.Context, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		out[id] = id + "@example.com"
	}
	return out, nil
}

func previewPinsProxy(t *testing.T, pins *memoryCommentPins) *Proxy {
	t.Helper()
	b := di.NewBuilder()
	if err := di.AddScoped(b, func(di.Resolver) (input.ScopeContext, error) { return &fakeScopeCtx{}, nil }); err != nil {
		t.Fatal(err)
	}
	if err := di.AddScoped(b, func(di.Resolver) (output.PermissionEnforcer, error) { return fakeEnforcer{}, nil }); err != nil {
		t.Fatal(err)
	}
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", TicketID: "ticket-1", Status: environment.StatusRunning}
	create := createpin.NewUseCase(pins, broadcast.NoopBroadcast)
	createMessage := createpinmsg.NewUseCase(pins, broadcast.NoopBroadcast)
	update := updatepin.NewUseCase(pins, broadcast.NoopBroadcast)
	p, err := NewProxy(ProxyConfig{
		EnvironmentDomain: "localhost",
		Accounts:          previewPinAccounts{},
		PreviewPins: PreviewPinOperations{
			Repository: func(*http.Request) (output.CommentPinRepository, error) { return pins, nil },
			Create: func(r *http.Request, cmd createpin.Command) (createpin.Response, error) {
				return create.Execute(r.Context(), cmd)
			},
			CreateMessage: func(r *http.Request, cmd createpinmsg.Command) (createpinmsg.Response, error) {
				return createMessage.Execute(r.Context(), cmd)
			},
			Update: func(r *http.Request, cmd updatepin.Command) (updatepin.Response, error) {
				return update.Execute(r.Context(), cmd)
			},
			CanInProject: func(*http.Request, string, string, string, string) error { return nil },
		},
	}, b.Build(), fakeRouting{row: row, endpoints: []environment.Endpoint{{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "web", ContainerPort: 3000}}}, nil, fakeAuth{}, "test-session-secret")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func previewPinsRequest(method, path, cookie, body string) *http.Request {
	req := httptest.NewRequest(method, "https://"+testRouteID+".naoki.localhost"+path, strings.NewReader(body))
	req.Host = testRouteID + ".naoki.localhost"
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: envshared.EnvironmentAccessCookieName(), Value: cookie})
	}
	return req
}

func callPreviewPins(p *Proxy, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	p.Wrap(http.NotFoundHandler()).ServeHTTP(rec, req)
	return rec
}

func TestPreviewPins_RejectsInvalidSessionAndBrowserRequests(t *testing.T) {
	pins := &memoryCommentPins{pins: map[string]commentpin.Pin{}}
	p := previewPinsProxy(t, pins)
	withTools := mintTestSession(t, p, true)
	withoutTools := mintTestSession(t, p, false)
	cases := []struct {
		name   string
		cookie string
		header func(*http.Request)
		want   int
	}{
		{name: "no cookie", want: http.StatusUnauthorized},
		{name: "no preview tools", cookie: withoutTools, want: http.StatusNotFound},
		{name: "missing agent header", cookie: withTools, want: http.StatusForbidden},
		{name: "cross site", cookie: withTools, header: func(r *http.Request) {
			r.Header.Set("X-Naoki-Agent", "1")
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}, want: http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := previewPinsRequest(http.MethodGet, previewPinsPath+"?route=/", tc.cookie, "")
			if tc.header != nil {
				tc.header(req)
			}
			rec := callPreviewPins(p, req)
			if rec.Code != tc.want {
				t.Fatalf("code = %d, want %d", rec.Code, tc.want)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestPreviewPins_EndpointDerivationAndListFilter(t *testing.T) {
	if got := previewEndpointKey(&environment.Endpoint{ContainerName: "web", ContainerPort: 3000}); got != "web:3000" {
		t.Fatalf("endpoint = %q", got)
	}
	endpoint := "web:3000"
	other := "api:3000"
	pins := &memoryCommentPins{pins: map[string]commentpin.Pin{
		"legacy": {ID: "legacy", TicketID: "ticket-1", Route: "/", Selector: "main"},
		"local":  {ID: "local", TicketID: "ticket-1", Route: "/", Endpoint: &endpoint, Selector: "main"},
		"other":  {ID: "other", TicketID: "ticket-1", Route: "/", Endpoint: &other, Selector: "main"},
		"route":  {ID: "route", TicketID: "ticket-1", Route: "/about", Endpoint: &endpoint, Selector: "main"},
	}}
	p := previewPinsProxy(t, pins)
	req := previewPinsRequest(http.MethodGet, previewPinsPath+"?route=/", mintTestSession(t, p, true), "")
	req.Header.Set("X-Naoki-Agent", "1")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := callPreviewPins(p, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d: %s", rec.Code, rec.Body.String())
	}
	var got previewPinsResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Endpoint != endpoint || len(got.Pins) != 2 {
		t.Fatalf("response = %#v", got)
	}
}

func TestPreviewPins_RejectsPinFromAnotherTicket(t *testing.T) {
	pins := &memoryCommentPins{pins: map[string]commentpin.Pin{
		"other": {ID: "other", TicketID: "ticket-2", Route: "/", Selector: "main"},
	}}
	p := previewPinsProxy(t, pins)
	req := previewPinsRequest(http.MethodPost, previewPinsPath+"/other/messages", mintTestSession(t, p, true), `{"text":"reply"}`)
	req.Header.Set("X-Naoki-Agent", "1")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := callPreviewPins(p, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestPreviewPins_CreateReplyAndResolve(t *testing.T) {
	pins := &memoryCommentPins{pins: map[string]commentpin.Pin{}}
	p := previewPinsProxy(t, pins)
	cookie := mintTestSession(t, p, true)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := previewPinsRequest(method, path, cookie, body)
		req.Header.Set("X-Naoki-Agent", "1")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		return callPreviewPins(p, req)
	}
	created := call(http.MethodPost, previewPinsPath, `{"route":"/","selector":"main","label":"main","anchorX":1,"anchorY":2,"pageX":3,"pageY":4,"message":"first","context":{"component":"Hero","ancestors":[{"tag":"button","id":"save","cls":"primary","component":"Button"}],"text":"Save"}}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", created.Code, created.Body.String())
	}
	var pin previewPin
	if err := json.NewDecoder(created.Body).Decode(&pin); err != nil {
		t.Fatal(err)
	}
	if pin.Endpoint == nil || *pin.Endpoint != "web:3000" || pin.Context == nil || pin.Context.Component != "Hero" || pin.Messages[0].Author.Name != "acct-1@example.com" {
		t.Fatalf("created pin = %#v", pin)
	}
	listed := call(http.MethodGet, previewPinsPath+"?route=/", "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list = %d: %s", listed.Code, listed.Body.String())
	}
	var list previewPinsResponse
	if err := json.NewDecoder(listed.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	if len(list.Pins) != 1 || list.Pins[0].Context == nil || list.Pins[0].Context.Text != "Save" {
		t.Fatalf("listed context = %#v", list.Pins)
	}
	replied := call(http.MethodPost, previewPinsPath+"/"+pin.ID+"/messages", `{"text":"reply"}`)
	if replied.Code != http.StatusCreated {
		t.Fatalf("reply = %d: %s", replied.Code, replied.Body.String())
	}
	resolved := call(http.MethodPatch, previewPinsPath+"/"+pin.ID, `{"resolved":true}`)
	if resolved.Code != http.StatusOK {
		t.Fatalf("resolve = %d: %s", resolved.Code, resolved.Body.String())
	}
	if err := json.NewDecoder(resolved.Body).Decode(&pin); err != nil {
		t.Fatal(err)
	}
	if !pin.Resolved || len(pin.Messages) != 2 {
		t.Fatalf("resolved pin = %#v", pin)
	}
}

func TestPreviewPins_RejectsInvalidContext(t *testing.T) {
	pins := &memoryCommentPins{pins: map[string]commentpin.Pin{}}
	p := previewPinsProxy(t, pins)
	cookie := mintTestSession(t, p, true)
	base := `{"route":"/","selector":"main","message":"first","context":`
	cases := []struct {
		name    string
		context string
	}{
		{name: "unknown key", context: `{"text":"x","extra":true}`},
		{name: "wrong shape", context: `"not an object"`},
		{name: "ancestor missing tag", context: `{"ancestors":[{"id":"x"}]}`},
		{name: "component cap", context: `{"component":"` + strings.Repeat("x", commentpin.ContextMaxComponent+1) + `"}`},
		{name: "too many ancestors", context: `{"ancestors":[{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"}]}`},
		{name: "JSON size cap", context: `{"text":"x",` + strings.Repeat(" ", commentpin.ContextMaxJSONBytes) + `"component":"y"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := previewPinsRequest(http.MethodPost, previewPinsPath, cookie, base+tc.context+"}")
			req.Header.Set("X-Naoki-Agent", "1")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			rec := callPreviewPins(p, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("code = %d, want %d: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}
