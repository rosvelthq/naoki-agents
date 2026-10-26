package environments

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

// EntryWorkspace is the browser-facing service. Prefer a repo whose short name
// contains "frontend"; otherwise use the last linked repo.
func EntryWorkspace(workspaces []interfaces.ExecWorkspace) interfaces.ExecWorkspace {
	for i := len(workspaces) - 1; i >= 0; i-- {
		if strings.Contains(strings.ToLower(workspaces[i].ShortName), "frontend") {
			return workspaces[i]
		}
	}
	if len(workspaces) == 0 {
		return interfaces.ExecWorkspace{}
	}
	return workspaces[len(workspaces)-1]
}

// Service is what this package needs in order to name a service: a workspace's
// short name and its NAOKIFILE.
//
// It exists because ServiceName used to take a use case's Workspace, and a
// library function that names a use case's type cannot be called without it —
// which is how the CLI ended up constructing a ticket-pipeline value just to ask
// for a service name. Two fields is what the question actually needs.
type Service struct {
	ShortName string
	Naoki     naokifile.Naokifile
}

// ServiceName is the workspace's primary service identity in an environment group.
// It is not a declared config field: it is read from the generative token the
// service puts in its own IMAGE.PORTS (${nki.service.<name>.port}:<listen>) — that
// token both names the service and is what activates its exposure. Absent any nki
// port token (a plain non-generative NAOKIFILE) it falls back to the repo short
// name. This name is the Ecosystem.Boot key, the primary network name,
// and the default NKI__SERVICE__* face when the NAOKIFILE declares only one slug.
func ServiceName(s Service) string {
	specs, err := s.Naoki.Image.ResolvedPorts()
	if err == nil {
		for _, s := range specs {
			if s.HostExpr == "" {
				continue
			}
			if name, _, ok := ParseNkiServiceRef(s.HostExpr); ok && name != "" {
				return name
			}
		}
	}
	return s.ShortName
}

// routedContainerPort returns the container port to expose publicly and whether the
// service is externally routed. A service is routed when it declares an external
// `.port` token in IMAGE.PORTS; a NAOKIFILE with no nki port token at all falls back
// to routing its primary port (legacy). A service that declares only `.net_port`
// tokens is internal-only and not routed.
func routedContainerPort(specs []naokifile.PortSpec) (containerPort uint16, routed bool) {
	sawToken := false
	for _, s := range specs {
		if s.HostExpr == "" {
			continue
		}
		sawToken = true
		if _, field, ok := ParseNkiServiceRef(s.HostExpr); ok && field == "port" {
			return s.ContainerPort, true
		}
	}
	if !sawToken && len(specs) > 0 {
		return specs[0].ContainerPort, true // legacy: no generative token, route primary
	}
	return 0, false
}

// ServiceKeys returns inter-service aliases (service names) in link order.
func ServiceKeys(workspaces []interfaces.ExecWorkspace) []string {
	keys := make([]string, len(workspaces))
	for i, ws := range workspaces {
		keys[i] = ServiceName(Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
	}
	return keys
}

// PublishedPort is a compose-style host:container mapping persisted for routing.
type PublishedPort struct {
	HostPort      int
	ContainerPort int
}

// ServiceBinding is one NKI face of a workspace in a group: a slug used for
// NKI__SERVICE__* names and the environment network name, optional public route
// UUID, and the listen port for that slug. Several bindings may share the same
// EnvironmentKey (one Ecosystem.Boot per workspace).
type ServiceBinding struct {
	Slug           string
	EnvironmentKey string // Boot() key / primary network name (= ServiceName(ws))
	ListenPort     int    // listen port for THIS slug
	RouteID        string // endpoint id → {RouteID}.naoki.{domain}; empty when not routed
	PortSpec       []naokifile.PortSpec
}

// AssignServiceBindings allocates one binding per declared NKI slug across the
// group. Each workspace still boots one environment (EnvironmentKey = ServiceName);
// extra slugs are additional network names on that same environment — including
// when several ${nki.service.<slug>.port} lines share one container listen port.
// Host ports stay 0 so the PodDriver assigns them at create time.
// NFile host:listen host sides are ignored.
// RouteID is set only when the slug's IMAGE.PORTS token uses `.port` (not
// `.net_port`); legacy NAOKIFILEs with no nki token are routed on their primary port.
func AssignServiceBindings(workspaces []interfaces.ExecWorkspace) (map[string]ServiceBinding, error) {
	out := make(map[string]ServiceBinding)
	for _, ws := range workspaces {
		envKey := ServiceName(Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		specs, err := ws.Naoki.Image.ResolvedPorts()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", envKey, err)
		}
		assigned := make([]naokifile.PortSpec, 0, len(specs))
		for _, spec := range specs {
			proto := spec.Protocol
			if proto == "" {
				proto = "tcp"
			}
			assigned = append(assigned, naokifile.PortSpec{
				ContainerPort: spec.ContainerPort,
				HostPort:      0, // provider assigns ephemeral host publish
				Protocol:      proto,
			})
		}
		// Multi-face NAOKIFILEs may list the same listen port several times; publish once.
		assigned = naokifile.UniquePublishPorts(assigned)
		slugs, err := DeclaredNkiServiceSlugs(Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		if err != nil {
			return nil, err
		}
		for _, slug := range slugs {
			listenPort, field, found := slugPortFromSpecs(specs, slug)
			if !found {
				// Legacy / no HostExpr: DeclaredNkiServiceSlugs returned ShortName.
				if len(specs) > 0 {
					listenPort = int(specs[0].ContainerPort)
				}
				field = "port"
			}
			var routeID string
			if field == "port" {
				if routeID, err = newRouteID(); err != nil {
					return nil, fmt.Errorf("%s: route id: %w", slug, err)
				}
			}
			b := ServiceBinding{
				Slug:           slug,
				EnvironmentKey: envKey,
				ListenPort:     listenPort,
				RouteID:        routeID,
			}
			if slug == envKey {
				b.PortSpec = assigned
			} else if listenPort > 0 {
				// Secondary face: single-port list for callers that still read
				// PortSpec[0]; ListenPort is authoritative.
				b.PortSpec = []naokifile.PortSpec{{
					ContainerPort: uint16(listenPort),
					HostPort:      0,
					Protocol:      "tcp",
				}}
			}
			out[slug] = b
		}
	}
	return out, nil
}

// slugPortFromSpecs finds the IMAGE.PORTS line whose HostExpr names slug.
func slugPortFromSpecs(specs []naokifile.PortSpec, slug string) (listenPort int, field string, ok bool) {
	for _, s := range specs {
		if s.HostExpr == "" {
			continue
		}
		name, f, parsed := ParseNkiServiceRef(s.HostExpr)
		if !parsed || name != slug {
			continue
		}
		return int(s.ContainerPort), f, true
	}
	return 0, "", false
}

func newRouteID() (string, error) {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x70 // UUID v7
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// AssertHostPortBindingsUnique fails when two services request the same fixed host port.
func AssertHostPortBindingsUnique(workspaces []interfaces.ExecWorkspace) error {
	seen := make(map[uint16]string, len(workspaces))
	for _, ws := range workspaces {
		specs, err := ws.Naoki.Image.ResolvedPorts()
		if err != nil {
			return fmt.Errorf("%s: %w", ws.ShortName, err)
		}
		for _, spec := range specs {
			if spec.HostPort == 0 {
				continue
			}
			if prev, dup := seen[spec.HostPort]; dup {
				return fmt.Errorf(
					"environment boot: host port %d conflict between %q and %q",
					spec.HostPort, prev, ws.ShortName,
				)
			}
			seen[spec.HostPort] = ws.ShortName
		}
	}
	return nil
}

// DeclaredNkiServiceSlugs are the service identities a workspace claims in the
// group. Every ${nki.service.<slug>.*} token in IMAGE.PORTS counts — not only the
// first — because one NAOKIFILE may expose several faces and a second workspace
// must not reuse any of those slugs. With no nki port token, the claim is the
// repo short name (legacy / non-generative NAOKIFILE).
func DeclaredNkiServiceSlugs(svc Service) ([]string, error) {
	specs, err := svc.Naoki.Image.ResolvedPorts()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", svc.ShortName, err)
	}
	seen := make(map[string]struct{})
	var out []string
	for _, s := range specs {
		if s.HostExpr == "" {
			continue
		}
		name, _, ok := ParseNkiServiceRef(s.HostExpr)
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if len(out) == 0 {
		key := strings.TrimSpace(svc.ShortName)
		if key == "" {
			return nil, fmt.Errorf("environment: empty service identity (no nki port token and empty repo name)")
		}
		return []string{key}, nil
	}
	return out, nil
}

// AssertUniqueContainerNames fails when two workspaces in the group claim the
// same nki service slug (any ${nki.service.<slug>.*} in IMAGE.PORTS, or the repo
// short name when there is no token). Shared by platform boot and nkfile plan —
// a group network name / NKI__SERVICE__* key can only belong to one member.
func AssertUniqueContainerNames(workspaces []interfaces.ExecWorkspace) error {
	type claim struct {
		workspace string
		slug      string
	}
	seen := make(map[string]claim, len(workspaces))
	for _, ws := range workspaces {
		slugs, err := DeclaredNkiServiceSlugs(Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		if err != nil {
			return err
		}
		label := strings.TrimSpace(ws.ShortName)
		if label == "" {
			label = "(unnamed workspace)"
		}
		for _, slug := range slugs {
			if prev, dup := seen[slug]; dup {
				return fmt.Errorf(
					"duplicate nki service slug %q: claimed by %q and %q — rename one ${nki.service.%s.*} IMAGE.PORTS token",
					slug, prev.workspace, label, slug,
				)
			}
			seen[slug] = claim{workspace: label, slug: slug}
		}
	}
	return nil
}

// PeerServiceEnv maps NAOKI_SERVICE_<NAME>_URL for every declared NKI slug in the
// group (one URL per face), using that slug's listen port as http://slug:port.
func PeerServiceEnv(workspaces []interfaces.ExecWorkspace) (map[string]string, error) {
	out := make(map[string]string)
	for _, ws := range workspaces {
		slugs, err := DeclaredNkiServiceSlugs(Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		if err != nil {
			return nil, err
		}
		specs, err := ws.Naoki.Image.ResolvedPorts()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ServiceName(Service{ShortName: ws.ShortName, Naoki: ws.Naoki}), err)
		}
		for _, slug := range slugs {
			port, _, found := slugPortFromSpecs(specs, slug)
			if !found {
				p, err := ws.Naoki.Image.PrimaryPort()
				if err != nil {
					return nil, fmt.Errorf("%s: %w", slug, err)
				}
				port = int(p)
			}
			out[EnvVarForServiceURL(slug)] = fmt.Sprintf("http://%s:%d", slug, port)
		}
	}
	return out, nil
}

// EnvVarForServiceURL names an inter-service URL env var for a service key.
func EnvVarForServiceURL(serviceKey string) string {
	safe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(serviceKey), "-", "_"))
	return "NAOKI_SERVICE_" + safe + "_URL"
}

// NkiEndpointsFromBindings builds nki inputs: slug → variable *name* / network
// name, listen port → internal listen port (always emits net_*), and RouteID →
// public URL *value* when the service is externally routed (empty RouteID ⇒ net-only).
func NkiEndpointsFromBindings(bindings map[string]ServiceBinding) []NkiEndpoint {
	out := make([]NkiEndpoint, 0, len(bindings))
	for _, b := range bindings {
		port := b.ListenPort
		if port <= 0 && len(b.PortSpec) > 0 {
			port = int(b.PortSpec[0].ContainerPort)
		}
		if port <= 0 {
			continue
		}
		out = append(out, NkiEndpoint{
			Slug:          b.Slug,
			RouteID:       b.RouteID,
			ContainerPort: port,
		})
	}
	return out
}

// HealthCheckPath derives the HTTP path used for environment readiness on the entry service.
func HealthCheckPath(ws interfaces.ExecWorkspace, port int) string {
	if check, ok := ws.Naoki.Workflows.Scripts["CHECK"]; ok {
		body := flattenScript(check)
		switch {
		case strings.Contains(body, "/api/health"):
			return "/api/health"
		case strings.Contains(body, "/worker/health"):
			return "/worker/health"
		case strings.Contains(body, "+'/") || strings.Contains(body, `+"/`):
			return "/"
		}
	}
	return "/"
}
