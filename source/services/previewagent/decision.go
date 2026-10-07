package previewagent

import (
	"mime"
	"net/http"
	"strings"
)

// Injection requires, all at once:
//  1. the preview session opted in (the caller passes it: POST /open tools=1,
//     carried signed in the environment session token);
//  2. a document navigation: Sec-Fetch-Dest document|iframe and Sec-Fetch-Mode
//     navigate (requests without Sec-Fetch headers are never touched);
//  3. GET, not a WebSocket upgrade; the response 200, text/html, not
//     content-encoded.

// RequestQualifies decides on the request alone (a reverse proxy rewrites the
// outgoing request before the response exists) whether this exchange may
// carry the agent tag. optedIn is the session's preview-tools opt-in.
func RequestQualifies(r *http.Request, optedIn bool) bool {
	if !optedIn || r.Method != http.MethodGet || isWebSocketUpgrade(r) {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")), "navigate") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Dest"))) {
	case "document", "iframe":
		return true
	default:
		return false
	}
}

// PrepareUpstreamRequest asks the upstream for an identity-encoded full body
// on a qualifying request: no compression to splice into, and no conditional
// request that could answer 304 with a cached copy that lacks the tag.
func PrepareUpstreamRequest(out *http.Request) {
	for _, h := range []string{"Accept-Encoding", "If-None-Match", "If-Modified-Since", "If-Range", "Range"} {
		out.Header.Del(h)
	}
}

// InjectResponse wraps the body of a qualifying response (to a request that
// passed RequestQualifies) with the streaming injector; any other response
// passes through untouched.
func (a *Agent) InjectResponse(res *http.Response) {
	if a == nil || res.StatusCode != http.StatusOK || res.Request == nil || res.Request.Method != http.MethodGet {
		return
	}
	mediaType, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || mediaType != "text/html" {
		return
	}
	if enc := strings.TrimSpace(res.Header.Get("Content-Encoding")); enc != "" && !strings.EqualFold(enc, "identity") {
		return
	}
	res.Body = newInjector(res.Body, a.tag)
	res.ContentLength = -1
	res.Header.Del("Content-Length")
	res.Header.Del("ETag")
}

// isWebSocketUpgrade matches the proxy's own upgrade check: Connection names
// upgrade and Upgrade is websocket.
func isWebSocketUpgrade(r *http.Request) bool {
	if !strings.EqualFold(r.Header.Get("Connection"), "upgrade") &&
		!strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") {
		return false
	}
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}
