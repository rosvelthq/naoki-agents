package streamablehttp

import (
	"fmt"
	"net"
	"net/http"
	"syscall"
)

// ssrfControl runs after DNS resolution, at connect time (net.Dialer.
// Control), so it inspects the actual IP being dialed — closing the DNS
// rebinding TOCTOU window. It denies loopback, private (RFC 1918),
// link-local (incl. 169.254.0.0/16 metadata), and IPv6 ULA/loopback,
// unless allowPrivate is set (dev escape hatch).
func (p *Provider) ssrfControl(_, address string, _ syscall.RawConn) error {
	if p.allowPrivate {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("mcp dial: bad address %q", address)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("mcp dial: unresolved address")
	}
	if isDeniedIP(ip) {
		return fmt.Errorf("mcp dial: destination not allowed")
	}
	return nil
}

func isDeniedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	// IPv4-mapped IPv6 → check the embedded v4.
	if v4 := ip.To4(); v4 != nil {
		return v4.IsLoopback() || v4.IsPrivate() || v4.IsLinkLocalUnicast()
	}
	return false
}

// headerRoundTripper injects the resolved endpoint headers on every
// request, then delegates to base. Redirects re-use the same client, so
// the SSRF Control revalidates each hop's dialed IP.
type headerRoundTripper struct {
	headers map[string]string
	base    http.RoundTripper
}

func (h *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if len(h.headers) > 0 {
		req = req.Clone(req.Context())
		for k, v := range h.headers {
			req.Header.Set(k, v)
		}
	}
	return h.base.RoundTrip(req)
}
