package environments

import (
	"context"
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	envshared "naokiagents/service/core/application/library/environments"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// ProxyConfig tunes host parsing for environment subdomain routing.
type ProxyConfig struct {
	EnvironmentDomain     string
	SecureCookies         bool // CHIPS: Secure + SameSite=None + Partitioned (HTTPS iframe)
	AllowedSessionOrigins []string
}

// Proxy routes {port}--{environmentId}.environments.<domain> to containers on the environment network.
type Proxy struct {
	cfg           ProxyConfig
	container     *di.Container
	routing       output.EnvironmentRoutingReader
	env           output.EnvironmentsProvider
	authProvider  output.AuthProvider
	sessionTokens *envshared.SessionTokenSigner
}

func NewProxy(
	cfg ProxyConfig,
	container *di.Container,
	routing output.EnvironmentRoutingReader,
	env output.EnvironmentsProvider,
	authProvider output.AuthProvider,
	sessionSecret string,
) (*Proxy, error) {
	signer, err := envshared.NewSessionTokenSigner(sessionSecret)
	if err != nil {
		return nil, err
	}
	return &Proxy{
		cfg:           cfg,
		container:     container,
		routing:       routing,
		env:           env,
		authProvider:  authProvider,
		sessionTokens: signer,
	}, nil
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

		if isWebSocketUpgrade(r) {
			clearProxyDeadlines(w)
		}
		if r.URL.Path == envshared.SessionPath {
			if r.Method == http.MethodOptions {
				p.allowEnvironmentSessionCORS(w, r)
				w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			p.handleSession(w, r, hostRoute)
			return
		}
		p.withEnvironmentAuth(w, r, hostRoute, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p.serve(w, r, hostRoute.EnvironmentID, hostRoute.Port)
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

func (p *Proxy) mintEnvironmentSessionCookie(w http.ResponseWriter, accountID, environmentID string) error {
	tok, err := p.sessionTokens.Mint(envshared.SessionTokenClaims{
		AccountID:     accountID,
		EnvironmentID: environmentID,
	})
	if err != nil {
		return err
	}
	p.setEnvironmentHostAccessCookie(w, tok)
	return nil
}

func (p *Proxy) environmentAccountFromCookie(r *http.Request, host envshared.ParsedEnvironmentHost) (*auth.Account, bool) {
	tok := environmentSessionFromCookie(r)
	if tok == "" {
		return nil, false
	}
	claims, err := p.sessionTokens.Verify(tok)
	if err != nil {
		return nil, false
	}
	if claims.EnvironmentID != host.EnvironmentID {
		return nil, false
	}
	return &auth.Account{ID: claims.AccountID}, true
}

func (p *Proxy) withEnvironmentAuth(w http.ResponseWriter, r *http.Request, host envshared.ParsedEnvironmentHost, next http.Handler) {
	if bootstrapAccessToken(r) != "" {
		redirectStripAccessToken(w, r)
		return
	}

	if acct, ok := p.environmentAccountFromCookie(r, host); ok {
		ctx := authctx.WithAccount(r.Context(), acct)
		next.ServeHTTP(w, r.WithContext(ctx))
		return
	}
	if environmentSessionFromCookie(r) != "" {
		ClearEnvironmentHostAccessCookie(w, p.cfg.SecureCookies)
	}

	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

func (p *Proxy) handleSession(w http.ResponseWriter, r *http.Request, host envshared.ParsedEnvironmentHost) {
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
	row, err := p.environmentRow(r.Context(), host.EnvironmentID)
	if err != nil || row == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if _, ok := p.enforceEnvironmentRead(w, r, acct.ID, row); !ok {
		return
	}
	if row.Status != environment.StatusRunning {
		http.Error(w, "environment not running", http.StatusBadGateway)
		return
	}

	if err := p.mintEnvironmentSessionCookie(w, acct.ID, host.EnvironmentID); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	redirect := strings.TrimSpace(r.FormValue("redirect"))
	if redirect != "" && strings.HasPrefix(redirect, "/") && !strings.HasPrefix(redirect, "//") {
		http.Redirect(w, r, redirect, http.StatusFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("<!DOCTYPE html><html><body></body></html>"))
}

func (p *Proxy) serve(w http.ResponseWriter, r *http.Request, environmentID string, hostPort int) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	row, endpoint, err := p.lookupRoute(r.Context(), environmentID, hostPort)
	if err != nil || row == nil {
		http.Error(w, "not found", http.StatusNotFound)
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

	upstream, err := p.env.ContainerReachableAddr(r.Context(), endpoint.ContainerRef, row.ID, endpoint.ContainerPort)
	if err != nil {
		http.Error(w, "upstream resolve failed", http.StatusBadGateway)
		return
	}
	p.proxyUpstream(w, r, endpoint, upstream)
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

func (p *Proxy) environmentRow(ctx context.Context, environmentID string) (*environment.Environment, error) {
	if p.routing == nil {
		return nil, nil
	}
	return p.routing.GetByID(ctx, environmentID)
}

func (p *Proxy) lookupRoute(ctx context.Context, environmentID string, hostPort int) (*environment.Environment, *environment.Endpoint, error) {
	if p.routing == nil {
		return nil, nil, nil
	}
	row, err := p.routing.GetByID(ctx, environmentID)
	if err != nil || row == nil {
		return nil, nil, err
	}
	endpoints, err := p.routing.ListEndpoints(ctx, environmentID)
	if err != nil {
		return nil, nil, err
	}
	ep, ok := envshared.ResolveRouteEndpoint(endpoints, hostPort)
	if !ok {
		return row, nil, nil
	}
	return row, &ep, nil
}
