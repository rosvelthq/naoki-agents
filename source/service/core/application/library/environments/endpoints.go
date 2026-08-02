package environments

import (
	"strings"

	domainenvironment "naokiagents/service/core/domain/environment"
)

// EndpointView is an API-facing environment route.
type EndpointView struct {
	ContainerName string
	Port          int // compose host publish (docker); not the public hostname
	ContainerPort int
	URL           string
	IsEntry       bool
}

// PickEntryEndpoint selects the iframe/default route from persisted endpoints.
// Mirrors EntryWorkspace: prefer a container whose name contains "frontend";
// otherwise the last endpoint. After boot, ListEndpoints returns insert order
// (ReplaceEndpoints stamps monotonic created_at; entry last via
// OrderEndpointsEntryLast). Pre-boot rows with identical created_at keep the
// prior container_name tie-break so behavior does not scramble until reboot.
func PickEntryEndpoint(endpoints []domainenvironment.Endpoint) (domainenvironment.Endpoint, bool) {
	if len(endpoints) == 0 {
		return domainenvironment.Endpoint{}, false
	}
	for i := len(endpoints) - 1; i >= 0; i-- {
		if strings.Contains(strings.ToLower(endpoints[i].ContainerName), "frontend") {
			return endpoints[i], true
		}
	}
	return endpoints[len(endpoints)-1], true
}

// OrderEndpointsEntryLast puts the boot entry service at the end of the slice
// so ListEndpoints (created_at ASC) + PickEntryEndpoint fallback match
// EntryWorkspace's "last linked" semantics even when some workspaces are not routed.
func OrderEndpointsEntryLast(endpoints []domainenvironment.Endpoint, entryKey string) []domainenvironment.Endpoint {
	entryKey = strings.TrimSpace(entryKey)
	if entryKey == "" || len(endpoints) < 2 {
		return endpoints
	}
	out := make([]domainenvironment.Endpoint, 0, len(endpoints))
	var entry *domainenvironment.Endpoint
	for i := range endpoints {
		if endpoints[i].ContainerName == entryKey {
			ep := endpoints[i]
			entry = &ep
			continue
		}
		out = append(out, endpoints[i])
	}
	if entry == nil {
		return endpoints
	}
	return append(out, *entry)
}

// ResolveRouteEndpoint maps a public route UUID (endpoint id) to a container.
func ResolveRouteEndpoint(endpoints []domainenvironment.Endpoint, routeID string) (domainenvironment.Endpoint, bool) {
	routeID = strings.TrimSpace(routeID)
	if routeID == "" {
		return domainenvironment.Endpoint{}, false
	}
	for _, ep := range endpoints {
		if ep.ID == routeID {
			return ep, true
		}
	}
	return domainenvironment.Endpoint{}, false
}

// BuildEndpointViews maps stored endpoints to public URLs keyed by endpoint id.
func BuildEndpointViews(
	_ string,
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
		if strings.TrimSpace(ep.ID) != "" {
			view.URL = PublicURL(ep.ID, environmentDomain, publicBaseURL)
		}
		out = append(out, view)
	}
	return out
}

// EntryURL returns the primary browser URL for an environment, if any endpoint exists.
func EntryURL(_ string, endpoints []domainenvironment.Endpoint, environmentDomain, publicBaseURL string) string {
	entry, ok := PickEntryEndpoint(endpoints)
	if !ok || strings.TrimSpace(entry.ID) == "" {
		return ""
	}
	return PublicURL(entry.ID, environmentDomain, publicBaseURL)
}
