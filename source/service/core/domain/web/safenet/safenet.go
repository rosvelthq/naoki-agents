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
		if isBlockedIP(ip) {
			return fmt.Errorf("%w: %q", ErrBlockedHost, host)
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, h)
	if err != nil {
		return fmt.Errorf("resolve host %q: %w", host, err)
	}
	for _, addr := range ips {
		if isBlockedIP(addr.IP) {
			return fmt.Errorf("%w: %q", ErrBlockedHost, host)
		}
	}
	return nil
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsUnspecified()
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
