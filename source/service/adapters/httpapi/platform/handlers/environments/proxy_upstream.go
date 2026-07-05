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
// request (WAF-style: auth at the edge only) so dev apps (Next.js Server Actions, HMR)
// validate Host/Origin against the public environment URL, not the container address.
func applyTransparentForwardHeaders(in, out *http.Request) {
	clientHost := clientFacingHost(in)
	if clientHost == "" {
		return
	}
	proto := forwardedProto(in)
	out.Host = clientHost
	out.Header.Set("Host", clientHost)
	out.Header.Set("X-Forwarded-Host", clientHost)
	out.Header.Set("X-Forwarded-Proto", proto)
	if ip, _, err := net.SplitHostPort(in.RemoteAddr); err == nil && ip != "" {
		out.Header.Set("X-Forwarded-For", ip)
	}
	if origin := strings.TrimSpace(in.Header.Get("Origin")); origin != "" {
		out.Header.Set("Origin", origin)
	}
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

	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			out := pr.Out
			out.URL.Scheme = u.Scheme
			out.URL.Host = u.Host
			out.URL.RawQuery = stripAccessTokenQuery(out.URL.RawQuery)
			applyTransparentForwardHeaders(pr.In, out)
		},
		ModifyResponse: stripEnvironmentFrameHeaders,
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
			http.Error(rw, "upstream unavailable", http.StatusBadGateway)
			_ = req
			_ = err
		},
	}
	proxy.ServeHTTP(w, r)
}
