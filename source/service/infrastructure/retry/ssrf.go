package retry

import (
	"fmt"
	"net"
	"net/http"
	"syscall"
	"time"

	"naokiagents/service/core/domain/web/safenet"
)

const customEndpointResponseHeaderTimeout = 30 * time.Second

// NewSSRFGuardedHTTPClient creates the transport used exclusively for an
// organization-controlled OpenAI-compatible endpoint. The address is checked
// at dial time so DNS rebinding cannot bypass the guard.
func NewSSRFGuardedHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
				Control:   ssrfDialControl,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: customEndpointResponseHeaderTimeout,
			ExpectContinueTimeout: time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func ssrfDialControl(_ string, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("custom endpoint dial: invalid address")
	}
	ip := net.ParseIP(host)
	if ip == nil || safenet.IsBlockedIP(ip) {
		return fmt.Errorf("custom endpoint dial: destination not allowed")
	}
	return nil
}
