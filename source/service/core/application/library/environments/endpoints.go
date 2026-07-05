package environments

import (
	"strings"

	domainenvironment "naokiagents/service/core/domain/environment"
)

// EndpointView is an API-facing environment route.
type EndpointView struct {
	ContainerName string
	Port          int // public host/route port (hostname segment)
	ContainerPort int
	URL           string
	IsEntry       bool
}

// PickEntryEndpoint selects the iframe/default route from persisted endpoints.
func PickEntryEndpoint(endpoints []domainenvironment.Endpoint) (domainenvironment.Endpoint, bool) {
	if len(endpoints) == 0 {
		return domainenvironment.Endpoint{}, false
	}
	for _, ep := range endpoints {
		if strings.Contains(strings.ToLower(ep.ContainerName), "frontend") {
			return ep, true
		}
	}
	return endpoints[len(endpoints)-1], true
}

// ResolveRouteEndpoint maps a public host port to a container on the environment network.
func ResolveRouteEndpoint(endpoints []domainenvironment.Endpoint, hostPort int) (domainenvironment.Endpoint, bool) {
	for _, ep := range endpoints {
		if ep.HostPort == hostPort {
			return ep, true
		}
	}
	return domainenvironment.Endpoint{}, false
}

// BuildEndpointViews maps stored endpoints to public URLs (one URL per published host port).
func BuildEndpointViews(
	environmentID string,
	endpoints []domainenvironment.Endpoint,
	environmentDomain, publicBaseURL string,
) []EndpointView {
	entry, _ := PickEntryEndpoint(endpoints)
	out := make([]EndpointView, 0, len(endpoints))
	for _, ep := range endpoints {
		isEntry := ep.ContainerName == entry.ContainerName && ep.HostPort == entry.HostPort
		view := EndpointView{
			ContainerName: ep.ContainerName,
			Port:          ep.HostPort,
			ContainerPort: ep.ContainerPort,
			IsEntry:       isEntry,
		}
		if ep.HostPort > 0 {
			view.URL = PublicURL(ep.HostPort, environmentID, environmentDomain, publicBaseURL)
		}
		out = append(out, view)
	}
	return out
}

// EntryURL returns the primary browser URL for an environment, if any endpoint exists.
func EntryURL(environmentID string, endpoints []domainenvironment.Endpoint, environmentDomain, publicBaseURL string) string {
	entry, ok := PickEntryEndpoint(endpoints)
	if !ok || entry.HostPort <= 0 {
		return ""
	}
	return PublicURL(entry.HostPort, environmentID, environmentDomain, publicBaseURL)
}
