package retry

import (
	"net"
	"net/http"
	"time"
)

const defaultResponseHeaderTimeout = 2 * time.Minute

// NewHTTPClient builds an HTTP client for LLM adapters.
//
// It intentionally omits http.Client.Timeout so a long streaming body is not
// killed by a fixed wall clock covering the entire request. Hang protection
// is limited to dial/TLS and waiting for response headers; the caller's
// context (agent wall clock) bounds the overall work.
func NewHTTPClient(responseHeaderTimeout time.Duration) *http.Client {
	if responseHeaderTimeout <= 0 {
		responseHeaderTimeout = defaultResponseHeaderTimeout
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: responseHeaderTimeout,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}
}
