package environments

import (
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"naokiagents/service/core/domain/environment"
)

type browserOriginCtxKey struct{}

func withBrowserOrigin(ctx context.Context, origin string) context.Context {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return ctx
	}
	return context.WithValue(ctx, browserOriginCtxKey{}, origin)
}

func browserOriginFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(browserOriginCtxKey{}).(string)
	return v
}

func isWebSocketUpgrade(r *http.Request) bool {
	if !strings.EqualFold(r.Header.Get("Connection"), "upgrade") &&
		!strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") {
		return false
	}
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

func forwardedProto(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		return proto
	}
	return "http"
}

func clientFacingHost(r *http.Request) string {
	if host := strings.TrimSpace(r.Host); host != "" {
		return host
	}
	return strings.TrimSpace(r.Header.Get("Host"))
}

// applyTransparentForwardHeaders preserves the browser-visible host on the upstream
// request so a dev app sees a trusted same-origin localhost request. Framework
// dev-mode cross-origin guards (Next.js allowedDevOrigins / Server Actions, Vite
// allowedHosts) allow their own init host (localhost by default) — never an
// arbitrary Origin that merely matches Host. Presenting localhost here makes the
// guard pass WITHOUT the platform rewriting the app's config files. The real public
// identity is preserved in X-Forwarded-* for apps that opt to read it; those get
// their public URL from NKI__SERVICE__* / APP_URL env, not by sniffing Host.
func applyEdgeForwardHeaders(in, out *http.Request) {
	if clientHost := clientFacingHost(in); clientHost != "" {
		out.Header.Set("X-Forwarded-Host", clientHost)
		out.Header.Set("X-Forwarded-Proto", forwardedProto(in))
	}
	if ip, _, err := net.SplitHostPort(in.RemoteAddr); err == nil && ip != "" {
		out.Header.Set("X-Forwarded-For", ip)
	}
	// Match the container's own listen port so the localhost origin lines up whether
	// the guard compares host-only or host:port.
	localHost := "localhost"
	if _, port, err := net.SplitHostPort(out.URL.Host); err == nil && port != "" {
		localHost = "localhost:" + port
	}
	out.Host = localHost
	out.Header.Set("Host", localHost)
	out.Header.Set("Origin", "http://"+localHost)
}

func clearProxyDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
}

func (p *Proxy) proxyUpstream(
	w http.ResponseWriter,
	r *http.Request,
	endpoint *environment.Endpoint,
	upstreamAddr string,
	environmentID string,
) {
	if isWebSocketUpgrade(r) {
		clearProxyDeadlines(w)
	}
	u, err := url.Parse("http://" + upstreamAddr)
	if err != nil {
		http.Error(w, "bad upstream", http.StatusInternalServerError)
		return
	}
	_ = endpoint

	browserOrigin := strings.TrimSpace(r.Header.Get("Origin"))
	r = r.WithContext(withBrowserOrigin(r.Context(), browserOrigin))

	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			out := pr.Out
			out.URL.Scheme = u.Scheme
			out.URL.Host = u.Host
			out.URL.RawQuery = stripAccessTokenQuery(out.URL.RawQuery)
			applyEdgeForwardHeaders(pr.In, out)
		},
		ModifyResponse: func(res *http.Response) error {
			_ = stripEnvironmentFrameHeaders(res)
			// Upstream saw Origin rewritten to localhost; its CORS headers are wrong
			// for sibling-host browser XHR. Replace with sibling reflection.
			for _, h := range []string{
				"Access-Control-Allow-Origin",
				"Access-Control-Allow-Credentials",
				"Access-Control-Allow-Headers",
				"Access-Control-Allow-Methods",
				"Access-Control-Expose-Headers",
			} {
				res.Header.Del(h)
			}
			origin := browserOriginFromCtx(res.Request.Context())
			if origin != "" && p.isSiblingEnvironmentOrigin(res.Request.Context(), origin, environmentID) {
				res.Header.Set("Access-Control-Allow-Origin", origin)
				res.Header.Set("Access-Control-Allow-Credentials", "true")
				res.Header.Set("Vary", "Origin")
			}
			return nil
		},
		Transport: &http.Transport{
			ForceAttemptHTTP2:     false,
			DisableCompression:    true,
			ResponseHeaderTimeout: 30 * time.Second,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				d := net.Dialer{Timeout: 10 * time.Second}
				return d.DialContext(ctx, network, upstreamAddr)
			},
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			if prefersHTML(req) {
				rw.Header().Set("Content-Type", "text/html; charset=utf-8")
				rw.Header().Set("Cache-Control", "no-store")
				rw.WriteHeader(http.StatusBadGateway)
				_, _ = rw.Write([]byte(upstreamReloadingHTML))
				return
			}
			http.Error(rw, "upstream unavailable", http.StatusBadGateway)
			_ = req
			_ = err
		},
	}
	proxy.ServeHTTP(w, r)
}

func prefersHTML(r *http.Request) bool {
	accept := strings.ToLower(r.Header.Get("Accept"))
	if accept == "" {
		// Navigations often omit Accept; treat as document.
		return r.Method == http.MethodGet || r.Method == http.MethodHead
	}
	if strings.Contains(accept, "text/html") {
		return true
	}
	// Explicit non-HTML (fetch/XHR/json) keeps the plain 502 string.
	if strings.Contains(accept, "application/json") ||
		strings.Contains(accept, "application/javascript") ||
		strings.Contains(accept, "text/event-stream") {
		return false
	}
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

// upstreamReloadingHTML is shown when the environment is RUNNING but the entry
// process (e.g. npm run dev) is briefly unreachable — typical after session edits.
const upstreamReloadingHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="2">
<title>Preview restarting…</title>
<style>
  body{font-family:system-ui,sans-serif;margin:2rem;color:#111;background:#fff}
  p{max-width:36rem;line-height:1.45}
  .muted{color:#666;font-size:.9rem}
</style>
</head>
<body>
  <h1>Preview restarting…</h1>
  <p>The app process is not answering yet (often after code changes / hot reload). This page refreshes automatically.</p>
  <p class="muted">If it stays here, reopen Preview from the ticket Environments panel.</p>
</body>
</html>
`
