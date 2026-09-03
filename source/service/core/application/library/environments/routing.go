package environments

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

const (
	// DefaultEnvironmentDomain is the dev parent domain (*.naoki.<domain>).
	DefaultEnvironmentDomain = "localhost"
	// environmentHostZone is the DNS label under which preview hosts live:
	// {crockford}.naoki.{domain} — stage: *.naoki.stg.rosvelt.com; prod: *.naoki.rosvelt.com.
	environmentHostZone = "naoki"
	// SessionPath establishes an HttpOnly environment session cookie (POST only).
	SessionPath = "/_naoki/session"
	// BootstrapSiblingsPath runs on the entry host after session mint: iframe-POSTs
	// sibling /_naoki/session while top-level is the entry host so CHIPS Partitioned
	// cookies land in the tab's partition (Open-in-tab). Iframe embed keeps
	// top-level=workbench and still gets the right partition.
	BootstrapSiblingsPath = "/_naoki/bootstrap-siblings"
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

// EnvironmentHostSuffix is the DNS suffix shared by all environment hosts (e.g. ".naoki.localhost").
func EnvironmentHostSuffix(environmentDomain string) string {
	return "." + environmentHostZone + "." + NormalizeEnvironmentDomain(environmentDomain)
}

// PublicHost builds {crockford(routeID)}.naoki.{domain}.
//
// One Crockford-Base32 label (26 chars, no hyphens) under the wildcard
// *.naoki.{domain}. The route id in the DB remains the endpoint UUID.
func PublicHost(routeID, environmentDomain string) string {
	return RouteHostLabel(routeID) + EnvironmentHostSuffix(environmentDomain)
}

// PublicURL builds the browser-facing environment URL routed through the API edge
// (e.g. https://{crockford}.naoki.localhost:8080).
func PublicURL(routeID, environmentDomain, publicBaseURL string) string {
	host := PublicHost(routeID, environmentDomain)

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
func SessionURL(routeID, environmentDomain, publicBaseURL string) string {
	return PublicURL(routeID, environmentDomain, publicBaseURL) + SessionPath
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
	RouteID string // endpoint id (UUID), decoded from the public label
}

// ParseEnvironmentHost parses {routeID}.naoki.{domain}.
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
	routeID, ok := parseRouteHostLabel(rest)
	if !ok {
		return ParsedEnvironmentHost{}, false
	}
	return ParsedEnvironmentHost{RouteID: routeID}, true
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
