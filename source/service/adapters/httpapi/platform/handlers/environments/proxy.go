package environments

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	envshared "naokiagents/service/core/application/library/environments"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/ecosystem"
	"naokiagents/services/previewagent"
)

// ecosystems is what proxying needs of the Ecosystems service: where a unit's port
// answers right now, once per request.
//
// It is Reaches and not the whole contract, and it is asked per request rather than
// read from the endpoint row on purpose. The row records the port the unit was
// published on when it booted; who republishes it, and on which host, is the
// driver's business — for docker that is 127.0.0.1 and an ephemeral port, for a node
// it is the node's own host. A proxy that assembled the address itself would be
// right for one driver and quietly wrong for the other.
type ecosystems interface {
	DialAddress(ctx context.Context, ref ecosystem.UnitRef, unitPort uint16) (string, error)
}

// ProxyConfig tunes host parsing for environment subdomain routing.
type ProxyConfig struct {
	EnvironmentDomain     string
	PublicBaseURL         string
	SecureCookies         bool // CHIPS: Secure + SameSite=None + Partitioned (HTTPS iframe)
	AllowedSessionOrigins []string
	// PreviewToolsOrigins are extra app origins (beyond AllowedSessionOrigins)
	// the preview agent accepts postMessage from. Validated at bootstrap.
	PreviewToolsOrigins []string
	// Accounts resolves the names shown by the standalone preview pin thread.
	// It is optional in focused proxy tests and falls back to account IDs there.
	Accounts output.AccountRepository
	// AvatarURLs resolves short-lived account avatar URLs by account ID. Empty
	// entries are omitted from Author because avatars are optional.
	AvatarURLs func(context.Context, []string) (map[string]string, error)
	// PreviewPins is wired at the presentation boundary because pin repositories
	// and use cases are request-scoped by organization.
	PreviewPins PreviewPinOperations
}

// Proxy routes {routeID}.naoki.<domain> to containers on the environment network.
type Proxy struct {
	cfg             ProxyConfig
	container       *di.Container
	routing         output.EnvironmentRoutingReader
	env             ecosystems
	authProvider    output.AuthProvider
	sessionTokens   *envshared.SessionTokenSigner
	terminalTickets *terminalTicketStore
	terminals       terminalEcosystems
	logger          output.Logger
	agent           *previewagent.Agent
}

func NewProxy(
	cfg ProxyConfig,
	container *di.Container,
	routing output.EnvironmentRoutingReader,
	env ecosystems,
	authProvider output.AuthProvider,
	sessionSecret string,
) (*Proxy, error) {
	signer, err := envshared.NewSessionTokenSigner(sessionSecret)
	if err != nil {
		return nil, err
	}
	terminalTickets, err := newTerminalTicketStore(sessionSecret, time.Now)
	if err != nil {
		return nil, err
	}
	agent, err := previewagent.New(previewagent.MergeOrigins(cfg.AllowedSessionOrigins, cfg.PreviewToolsOrigins))
	if err != nil {
		return nil, err
	}
	p := &Proxy{
		cfg:             cfg,
		container:       container,
		routing:         routing,
		env:             env,
		authProvider:    authProvider,
		sessionTokens:   signer,
		terminalTickets: terminalTickets,
		logger:          output.Discard,
		agent:           agent,
	}
	if terminals, ok := env.(terminalEcosystems); ok {
		p.terminals = terminals
	}
	return p, nil
}

// WithTerminalAuditLogger wires the structured audit sink used when a preview-host terminal opens.
func (p *Proxy) WithTerminalAuditLogger(logger output.Logger) *Proxy {
	if logger != nil {
		p.logger = logger
	}
	return p
}

func (p *Proxy) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hostRoute, ok := envshared.ParseEnvironmentHost(r.Host, p.cfg.EnvironmentDomain)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}

		// Own DI scope lifetime for environment-host traffic (not on orgMw).
		s := p.container.NewScope()
		defer func() { _ = s.Close() }()
		ctx, err := requestscope.Set(r.Context(), s)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		r = r.WithContext(ctx)

		endpoint, row, err := p.resolveRoute(r.Context(), hostRoute.RouteID)
		if err != nil || endpoint == nil || row == nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		if isWebSocketUpgrade(r) {
			clearProxyDeadlines(w)
		}
		if r.URL.Path == terminalPath {
			p.openTerminal(w, r, row, endpoint)
			return
		}
		if r.URL.Path == envshared.SessionPath {
			if r.Method == http.MethodOptions {
				p.allowEnvironmentSessionCORS(w, r)
				// Sibling endpoint origins also POST /_naoki/session during multi-host bootstrap.
				p.allowSiblingEnvironmentCORS(w, r, row.ID)
				w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			p.handleSession(w, r, row)
			return
		}
		// The agent script is the platform's, never the upstream's: answered here,
		// before the sibling-origin passthrough, and only with a session cookie.
		if r.URL.Path == previewagent.ScriptPath {
			p.withEnvironmentAuth(w, r, row.ID, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p.serveAgentScript(w, r, row)
			}))
			return
		}
		// Pin APIs belong to the preview origin, not the app behind it. Handle
		// these before sibling-origin and upstream proxy paths so an application
		// can never shadow them.
		if isPreviewPinsPath(r.URL.Path) {
			w.Header().Set("Cache-Control", "no-store")
			p.withEnvironmentAuth(w, r, row.ID, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p.servePreviewPins(w, r, row, endpoint)
			}))
			return
		}
		// Browser XHR between sibling hosts (SPA → API/IdP) sends CORS preflight
		// without cookies; answer it without auth when Origin is a sibling endpoint
		// of this same environment.
		if r.Method == http.MethodOptions && p.allowSiblingEnvironmentCORS(w, r, row.ID) {
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
			if reqHeaders := strings.TrimSpace(r.Header.Get("Access-Control-Request-Headers")); reqHeaders != "" {
				w.Header().Set("Access-Control-Allow-Headers", reqHeaders)
			} else {
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, X-Requested-With")
			}
			w.Header().Set("Access-Control-Max-Age", "3600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// Cross-host sibling XHR cannot attach the destination host-only cookie
		// (fetch credentials default is same-origin). Origin is browser-set; do not
		// special-case paths. Navigation (no Origin) still requires the cookie.
		// Do NOT write CORS on w here — ReverseProxy + ModifyResponse owns ACAO.
		//
		// WebSocket upgrades never take this path: Origin is trivially forged outside
		// a browser, and a terminal (ttyd) or desktop (noVNC) preview is interactive
		// only over WebSocket, so the session cookie is always required there. A
		// browser's sibling WebSocket carries the destination host's own cookie,
		// which the multi-host bootstrap sets on every endpoint host.
		if !isWebSocketUpgrade(r) && p.isCrossHostSiblingOrigin(r.Context(), r.Header.Get("Origin"), row.ID, hostRoute.RouteID) {
			p.servePublic(w, r, row, endpoint)
			return
		}
		p.withEnvironmentAuth(w, r, row.ID, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p.serve(w, r, row, endpoint)
		}))
	})
}

func (p *Proxy) allowEnvironmentSessionCORS(w http.ResponseWriter, r *http.Request) {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" || !p.isAllowedSessionOrigin(origin) {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Vary", "Origin")
}

// allowSiblingEnvironmentCORS reflects Origin when it is another public endpoint
// host of the same environment. Returns whether CORS headers were written.
func (p *Proxy) allowSiblingEnvironmentCORS(w http.ResponseWriter, r *http.Request, environmentID string) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" || !p.isSiblingEnvironmentOrigin(r.Context(), origin, environmentID) {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Vary", "Origin")
	return true
}

func (p *Proxy) isSiblingEnvironmentOrigin(ctx context.Context, origin, environmentID string) bool {
	_, row := p.resolveEnvironmentOrigin(ctx, origin)
	return row != nil && row.ID == environmentID
}

// isCrossHostSiblingOrigin is true when Origin is another public endpoint of the
// same environment (not this Host). Used to proxy credential-less browser XHR.
func (p *Proxy) isCrossHostSiblingOrigin(ctx context.Context, origin, environmentID, currentRouteID string) bool {
	ep, row := p.resolveEnvironmentOrigin(ctx, origin)
	if ep == nil || row == nil || row.ID != environmentID {
		return false
	}
	return ep.ID != "" && ep.ID != currentRouteID
}

func (p *Proxy) resolveEnvironmentOrigin(ctx context.Context, origin string) (*environment.Endpoint, *environment.Environment) {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Host == "" {
		return nil, nil
	}
	parsed, ok := envshared.ParseEnvironmentHost(u.Host, p.cfg.EnvironmentDomain)
	if !ok {
		return nil, nil
	}
	ep, row, err := p.resolveRoute(ctx, parsed.RouteID)
	if err != nil || ep == nil || row == nil {
		return nil, nil
	}
	return ep, row
}

func (p *Proxy) isAllowedSessionOrigin(origin string) bool {
	for _, allowed := range p.cfg.AllowedSessionOrigins {
		if origin == allowed {
			return true
		}
	}
	return false
}

func environmentSessionFromCookie(r *http.Request) string {
	c, err := r.Cookie(envshared.EnvironmentAccessCookieName())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

func bootstrapAccessToken(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("access_token"))
}

func (p *Proxy) setEnvironmentHostAccessCookie(w http.ResponseWriter, token string) {
	WriteEnvironmentHostAccessCookie(w, token, p.cfg.SecureCookies)
}

func (p *Proxy) mintEnvironmentSessionCookie(w http.ResponseWriter, accountID, environmentID string, previewTools bool) error {
	tok, err := p.sessionTokens.Mint(envshared.SessionTokenClaims{
		AccountID:     accountID,
		EnvironmentID: environmentID,
		PreviewTools:  previewTools,
	})
	if err != nil {
		return err
	}
	p.setEnvironmentHostAccessCookie(w, tok)
	return nil
}

func (p *Proxy) environmentSessionFromRequest(r *http.Request, environmentID string) (envshared.SessionTokenClaims, bool) {
	tok := environmentSessionFromCookie(r)
	if tok == "" {
		return envshared.SessionTokenClaims{}, false
	}
	claims, err := p.sessionTokens.Verify(tok)
	if err != nil {
		return envshared.SessionTokenClaims{}, false
	}
	if claims.EnvironmentID != environmentID {
		return envshared.SessionTokenClaims{}, false
	}
	return claims, true
}

func (p *Proxy) withEnvironmentAuth(w http.ResponseWriter, r *http.Request, environmentID string, next http.Handler) {
	if bootstrapAccessToken(r) != "" {
		redirectStripAccessToken(w, r)
		return
	}

	if claims, ok := p.environmentSessionFromRequest(r, environmentID); ok {
		ctx := authctx.WithAccount(r.Context(), &auth.Account{ID: claims.AccountID})
		ctx = withPreviewTools(ctx, claims.PreviewTools)
		next.ServeHTTP(w, r.WithContext(ctx))
		return
	}
	if environmentSessionFromCookie(r) != "" {
		ClearEnvironmentHostAccessCookie(w, p.cfg.SecureCookies)
	}

	p.allowSiblingEnvironmentCORS(w, r, environmentID)
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

func (p *Proxy) handleSession(w http.ResponseWriter, r *http.Request, row *environment.Environment) {
	p.allowEnvironmentSessionCORS(w, r)
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	token := strings.TrimSpace(r.FormValue("access_token"))
	if token == "" {
		token = bearerTokenFromRequest(r)
	}
	if token == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	acct, err := p.authProvider.ValidateToken(r.Context(), token)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// Same RBAC gate as serve(): a session cookie is an environment credential
	// and must not be minted for accounts without environment:read.
	if _, ok := p.enforceEnvironmentRead(w, r, acct.ID, row); !ok {
		return
	}
	if row.Status != environment.StatusRunning {
		http.Error(w, "environment not running", http.StatusBadGateway)
		return
	}

	// tools=1 is the client's preview-tools opt-in (web previews only); it is
	// signed into the cookie so the previewed app cannot turn it on itself.
	previewTools := strings.TrimSpace(r.FormValue("tools")) == "1"
	if err := p.mintEnvironmentSessionCookie(w, acct.ID, row.ID, previewTools); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	redirect := strings.TrimSpace(r.FormValue("redirect"))
	if then, ok := bootstrapThenPath(redirect); ok {
		siblingURLs := p.siblingSessionURLs(r, row.ID)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(renderBootstrapSiblingsHTML(siblingURLs, token, then, previewTools)))
		return
	}
	if redirect != "" && strings.HasPrefix(redirect, "/") && !strings.HasPrefix(redirect, "//") {
		http.Redirect(w, r, redirect, http.StatusFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("<!DOCTYPE html><html><body></body></html>"))
}

func (p *Proxy) siblingSessionURLs(r *http.Request, environmentID string) []string {
	if p.routing == nil {
		return nil
	}
	endpoints, err := p.routing.ListEndpoints(r.Context(), environmentID)
	if err != nil || len(endpoints) == 0 {
		return nil
	}
	hostRoute, ok := envshared.ParseEnvironmentHost(r.Host, p.cfg.EnvironmentDomain)
	current := ""
	if ok {
		current = hostRoute.RouteID
	}
	out := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		if ep.ID == "" || ep.ID == current {
			continue
		}
		out = append(out, envshared.SessionURL(ep.ID, p.cfg.EnvironmentDomain, p.cfg.PublicBaseURL))
	}
	return out
}

func (p *Proxy) serve(w http.ResponseWriter, r *http.Request, row *environment.Environment, endpoint *environment.Endpoint) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		p.allowSiblingEnvironmentCORS(w, r, row.ID)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// RBAC before any operational state: callers without environment:read must
	// not be able to distinguish "exists but not running" from "not found".
	r, ok = p.enforceEnvironmentRead(w, r, acct.ID, row)
	if !ok {
		return
	}
	if row.Status != environment.StatusRunning {
		http.Error(w, "environment not running", http.StatusBadGateway)
		return
	}
	if endpoint == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	upstream, err := p.upstreamFor(r.Context(), endpoint)
	if err != nil {
		http.Error(w, "upstream resolve failed", http.StatusBadGateway)
		return
	}
	p.proxyUpstream(w, r, endpoint, upstream, row.ID)
}

// servePublic proxies without an environment session cookie. Used for cross-host
// sibling Origin (SPA on web → api/identity on another endpoint of the same
// environment). Operational state is hidden from these callers (uniform 404)
// when the environment is not running, matching the RBAC opacity rule.
func (p *Proxy) servePublic(w http.ResponseWriter, r *http.Request, row *environment.Environment, endpoint *environment.Endpoint) {
	if row.Status != environment.StatusRunning || endpoint == nil || p.env == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	upstream, err := p.upstreamFor(r.Context(), endpoint)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	p.proxyUpstream(w, r, endpoint, upstream, row.ID)
}

// upstreamFor is where this endpoint's port answers now.
//
// The container port is an int in the row and a uint16 on the wire, and a row
// carrying something outside that range is not a port a driver could have
// published — so it is refused here rather than truncated into a different port.
func (p *Proxy) upstreamFor(ctx context.Context, endpoint *environment.Endpoint) (string, error) {
	if p.env == nil {
		return "", fmt.Errorf("proxy: no ecosystems service configured")
	}
	port := endpoint.ContainerPort
	if port <= 0 || port > math.MaxUint16 {
		return "", fmt.Errorf("proxy: endpoint %s has no usable container port %d", endpoint.ID, port)
	}
	return p.env.DialAddress(ctx, ecosystem.UnitRef(endpoint.ContainerRef), uint16(port))
}

func stripEnvironmentFrameHeaders(res *http.Response) error {
	// Iframe embed on the workbench requires stripping upstream frame lockdown headers.
	for _, h := range []string{
		"X-Frame-Options",
		"Content-Security-Policy",
		"Content-Security-Policy-Report-Only",
		"Cross-Origin-Embedder-Policy",
		"Cross-Origin-Opener-Policy",
		"Cross-Origin-Resource-Policy",
	} {
		res.Header.Del(h)
	}
	return nil
}

// enforceEnvironmentRead scopes the request to the environment's organization and
// requires environment:read on its project. Failures are written as 404 so callers
// cannot distinguish "no permission" from "not found".
// Scope lifetime is owned by [Proxy.Wrap]; this only binds the organization.
func (p *Proxy) enforceEnvironmentRead(w http.ResponseWriter, r *http.Request, accountID string, row *environment.Environment) (*http.Request, bool) {
	s, err := requestscope.Get(r.Context())
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return r, false
	}
	di.MustGet[input.ScopeContext](s).SetOrganizationID(row.OrganizationID)
	ctx := currentorganization.WithContextOrganizationID(r.Context(), row.OrganizationID)
	r = r.WithContext(ctx)

	enf := di.MustGet[output.PermissionEnforcer](s)
	if err := enf.CanInProject(r.Context(), accountID, row.ProjectID, "environment", "read"); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return r, false
	}
	return r, true
}

func (p *Proxy) resolveRoute(ctx context.Context, routeID string) (*environment.Endpoint, *environment.Environment, error) {
	if p.routing == nil {
		return nil, nil, nil
	}
	ep, err := p.routing.GetEndpointByID(ctx, routeID)
	if err != nil || ep == nil {
		return nil, nil, err
	}
	row, err := p.routing.GetByID(ctx, ep.EnvironmentID)
	if err != nil || row == nil {
		return nil, nil, err
	}
	return ep, row, nil
}
