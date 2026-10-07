package environments

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ComposePreviewToolsOrigins merges the optional PREVIEW_TOOLS_ORIGINS raw list
// with https://app.<domain> when domain is set (ENVIRONMENT__DOMAIN). The app
// host is what the browser reports as event.origin for the web shell; without
// it the injected agent never answers ready.
func ComposePreviewToolsOrigins(raw, domain string) ([]string, error) {
	domain = strings.TrimSpace(domain)
	if domain != "" {
		app := "https://app." + strings.TrimPrefix(domain, ".")
		if strings.TrimSpace(raw) == "" {
			raw = app
		} else {
			raw = raw + "," + app
		}
	}
	return ParsePreviewToolsOrigins(raw)
}

// ParsePreviewToolsOrigins parses a comma-separated list of app origins that may
// drive the preview agent over postMessage. Each entry must be a bare origin
// (scheme://host[:port], no path, query, fragment or userinfo) over https; plain
// http is accepted only for loopback hosts (localhost, *.localhost, 127.0.0.1,
// [::1]) so local development works. Entries are normalized to lower case and
// de-duplicated. Any invalid entry fails the whole list: a typo must surface at
// boot, not as a silently ignored origin.
func ParsePreviewToolsOrigins(raw string) ([]string, error) {
	seen := make(map[string]struct{})
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		origin, err := normalizePreviewToolsOrigin(part)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[origin]; ok {
			continue
		}
		seen[origin] = struct{}{}
		out = append(out, origin)
	}
	return out, nil
}

func normalizePreviewToolsOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Opaque != "" {
		return "", fmt.Errorf("preview tools origin %q: not an absolute origin", raw)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("preview tools origin %q: must be scheme://host[:port] only", raw)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	switch scheme {
	case "https":
	case "http":
		if !isLoopbackHost(host) {
			return "", fmt.Errorf("preview tools origin %q: http is only allowed for localhost", raw)
		}
	default:
		return "", fmt.Errorf("preview tools origin %q: scheme must be https", raw)
	}
	if host == "" || strings.ContainsAny(host, "*") {
		return "", fmt.Errorf("preview tools origin %q: invalid host", raw)
	}
	// Serialize the way a browser reports event.origin: default ports dropped,
	// IPv6 bracketed.
	hostPort := host
	if strings.Contains(host, ":") {
		hostPort = "[" + host + "]"
	}
	if port := u.Port(); port != "" && !(scheme == "https" && port == "443") && !(scheme == "http" && port == "80") {
		hostPort = net.JoinHostPort(host, port)
	}
	return scheme + "://" + hostPort, nil
}

func isLoopbackHost(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "127.0.0.1" || host == "::1"
}
