package httpclient

import (
	"fmt"
	"net"
	"net/http"
	"syscall"
	"time"
)

const dialTimeout = 10 * time.Second

// guardedClient builds an http.Client whose dials are checked at connect
// time against the SSRF denylist (unless allowPrivate). Discovered OAuth
// URLs are attacker-influenced, so every request goes through this guard.
func guardedClient(allowPrivate bool) *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout: dialTimeout,
				Control: ssrfControl(allowPrivate),
			}).DialContext,
			TLSHandshakeTimeout: dialTimeout,
		},
		// Redirects re-use this client, so each hop is re-validated by the
		// same Control func.
	}
}

func ssrfControl(allowPrivate bool) func(network, address string, c syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		if allowPrivate {
			return nil
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return fmt.Errorf("mcp oauth dial: bad address")
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return fmt.Errorf("mcp oauth dial: unresolved address")
		}
		if isDeniedIP(ip) {
			return fmt.Errorf("mcp oauth dial: destination not allowed")
		}
		return nil
	}
}

func isDeniedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.IsLoopback() || v4.IsPrivate() || v4.IsLinkLocalUnicast()
	}
	return false
}
