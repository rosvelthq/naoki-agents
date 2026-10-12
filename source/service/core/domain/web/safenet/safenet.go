// Package safenet provides SSRF guards for agent-facing HTTP clients.
package safenet

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxRedirects = 10

// ErrBlockedHost is returned when a target resolves to a non-public address.
var ErrBlockedHost = errors.New("blocked host")

// CheckRequestURL rejects non-http(s) URLs and non-public hosts.
func CheckRequestURL(ctx context.Context, rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("invalid url %q", rawURL)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("url must use http/https")
	}
	return CheckHost(ctx, parsed.Hostname())
}

// CheckHost rejects localhost names and non-public resolved addresses.
func CheckHost(ctx context.Context, host string) error {
	h := strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if h == "" || h == "localhost" {
		return fmt.Errorf("%w: %q", ErrBlockedHost, host)
	}
	if ip := net.ParseIP(h); ip != nil {
		if IsBlockedIP(ip) {
			return fmt.Errorf("%w: %q", ErrBlockedHost, host)
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, h)
	if err != nil {
		return fmt.Errorf("resolve host %q: %w", host, err)
	}
	for _, addr := range ips {
		if IsBlockedIP(addr.IP) {
			return fmt.Errorf("%w: %q", ErrBlockedHost, host)
		}
	}
	return nil
}

// IsBlockedIP is the shared SSRF denylist. Callers that resolve hostnames
// must apply it to the address used for the actual connection, not only a
// preflight DNS result.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		// To4 also handles IPv4-mapped IPv6 addresses.
		return blockedIPv4(v4)
	}
	// IPv6 forms that carry an IPv4 address the network may route to:
	// NAT64 (64:ff9b::/96 and 64:ff9b:1::/48) and 6to4 (2002::/16).
	if len(ip) == net.IPv6len {
		switch {
		case ip[0] == 0x00 && ip[1] == 0x64 && ip[2] == 0xff && ip[3] == 0x9b:
			return blockedIPv4(net.IP(ip[12:16])) || (ip[4] == 0x00 && ip[5] == 0x01)
		case ip[0] == 0x20 && ip[1] == 0x02:
			return blockedIPv4(net.IP(ip[2:6]))
		}
	}
	return false
}

func blockedIPv4(v4 net.IP) bool {
	return v4.IsLoopback() || v4.IsPrivate() || v4.IsLinkLocalUnicast() || v4.IsMulticast() ||
		v4[0] == 0 || // 0.0.0.0/8 "this network"
		(v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127) || // 100.64.0.0/10 CGNAT
		(v4[0] == 198 && (v4[1] == 18 || v4[1] == 19)) || // 198.18.0.0/15 benchmarking
		v4[0] >= 240 // 240.0.0.0/4 reserved, incl. 255.255.255.255
}

// Client returns an HTTP client that blocks private targets on every redirect hop.
func Client(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			return CheckRequestURL(req.Context(), req.URL.String())
		},
	}
}
