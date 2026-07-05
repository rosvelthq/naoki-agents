package environments

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	// DefaultEnvironmentDomain is the dev environment parent domain (*.environments.<domain>).
	DefaultEnvironmentDomain = "localhost"
	// SessionPath establishes an HttpOnly environment session cookie (POST only).
	SessionPath = "/_naoki/session"
	// EnvironmentAccessCookieMaxAge is the environment session cookie lifetime in seconds.
	EnvironmentAccessCookieMaxAge = 3600
)

var environmentHostUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// NormalizeEnvironmentDomain returns the configured environment parent domain or the dev default.
func NormalizeEnvironmentDomain(environmentDomain string) string {
	domain := strings.TrimSpace(environmentDomain)
	if domain == "" {
		return DefaultEnvironmentDomain
	}
	return strings.TrimPrefix(domain, ".")
}

// EnvironmentHostSuffix is the DNS suffix shared by all environment hosts (e.g. ".environments.localhost").
func EnvironmentHostSuffix(environmentDomain string) string {
	return ".environments." + NormalizeEnvironmentDomain(environmentDomain)
}

// PublicHost builds {port}--{environmentId}.environments.{domain}.
//
// Single DNS label before the shared suffix so one wildcard certificate
// (*.environments.{domain}) covers every environment at any scale. "--" is
// unambiguous: UUIDs never contain consecutive hyphens.
func PublicHost(port int, environmentID, environmentDomain string) string {
	return fmt.Sprintf("%d--%s%s", port, environmentID, EnvironmentHostSuffix(environmentDomain))
}

// PublicDevOriginHostname is the DNS hostname for Next.js allowedDevOrigins (no port).
func PublicDevOriginHostname(port int, environmentID, environmentDomain string) string {
	return PublicHost(port, environmentID, environmentDomain)
}

// PublicDevOriginHost is host:port for serverActions.allowedOrigins and Origin/Host parity checks.
func PublicDevOriginHost(port int, environmentID, environmentDomain, publicBaseURL string) string {
	host := PublicDevOriginHostname(port, environmentID, environmentDomain)
	base := strings.TrimSpace(publicBaseURL)
	if base == "" {
		return host
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" {
		return host
	}
	if edgePort := publicPort(u); edgePort != "" {
		return host + ":" + edgePort
	}
	return host
}

// PublicURL builds the browser-facing environment URL routed through the API edge.
func PublicURL(port int, environmentID, environmentDomain, publicBaseURL string) string {
	host := PublicHost(port, environmentID, environmentDomain)

	base := strings.TrimSpace(publicBaseURL)
	if base == "" {
		return "https://" + host
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" {
		return "https://" + host
	}
	if edgePort := publicPort(u); edgePort != "" {
		return fmt.Sprintf("%s://%s:%s", u.Scheme, host, edgePort)
	}
	return fmt.Sprintf("%s://%s", u.Scheme, host)
}

// SessionURL is the POST target that sets the environment session cookie on the environment host.
func SessionURL(port int, environmentID, environmentDomain, publicBaseURL string) string {
	return PublicURL(port, environmentID, environmentDomain, publicBaseURL) + SessionPath
}

func publicPort(u *url.URL) string {
	if u == nil {
		return ""
	}
	if p := u.Port(); p != "" {
		return p
	}
	if host, port, err := net.SplitHostPort(u.Host); err == nil && host != "" && port != "" {
		return port
	}
	return ""
}

const environmentAccessCookie = "naoki_environment_access"

// EnvironmentAccessCookieName is the HttpOnly cookie used for browser environment sessions.
func EnvironmentAccessCookieName() string { return environmentAccessCookie }

// ParsedEnvironmentHost is the result of parsing a environment subdomain host.
type ParsedEnvironmentHost struct {
	Port          int
	EnvironmentID string
}

// ParseEnvironmentHost parses {port}--{environmentId}.environments.{domain}.
func ParseEnvironmentHost(host, environmentDomain string) (ParsedEnvironmentHost, bool) {
	host = strings.TrimSpace(strings.Split(host, ":")[0])
	suffix := EnvironmentHostSuffix(environmentDomain)
	if !strings.HasSuffix(host, suffix) {
		return ParsedEnvironmentHost{}, false
	}
	rest := strings.TrimSuffix(host, suffix)
	if rest == "" || strings.Contains(rest, ".") {
		return ParsedEnvironmentHost{}, false
	}
	portLabel, environmentID, ok := strings.Cut(rest, "--")
	if !ok {
		return ParsedEnvironmentHost{}, false
	}
	port, err := strconv.Atoi(portLabel)
	if err != nil || port <= 0 || port > 65535 {
		return ParsedEnvironmentHost{}, false
	}
	if !environmentHostUUID.MatchString(environmentID) {
		return ParsedEnvironmentHost{}, false
	}
	return ParsedEnvironmentHost{
		Port:          port,
		EnvironmentID: environmentID,
	}, true
}

// SessionCORSOriginsFromBaseURL lists browser origins allowed to POST /_naoki/session with credentials.
func SessionCORSOriginsFromBaseURL(publicBaseURL string, extra ...string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(origin string) {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			return
		}
		if _, ok := seen[origin]; ok {
			return
		}
		seen[origin] = struct{}{}
		out = append(out, origin)
	}
	if u, err := url.Parse(strings.TrimSpace(publicBaseURL)); err == nil && u.Scheme != "" && u.Host != "" {
		add(u.Scheme + "://" + u.Host)
	}
	for _, o := range []string{
		"http://localhost:5173",
		"http://127.0.0.1:5173",
		"https://localhost:5173",
		"https://127.0.0.1:5173",
	} {
		add(o)
	}
	for _, o := range extra {
		add(o)
	}
	return out
}
