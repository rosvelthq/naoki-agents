package environments

import (
	"crypto/rand"
	"fmt"
	"strings"

	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/naokifile"
)

// EntryWorkspace is the browser-facing service. Prefer a repo whose short name
// contains "frontend"; otherwise use the last linked repo.
func EntryWorkspace(workspaces []proclib.WorkspaceEnv) proclib.WorkspaceEnv {
	for i := len(workspaces) - 1; i >= 0; i-- {
		if strings.Contains(strings.ToLower(workspaces[i].ShortName), "frontend") {
			return workspaces[i]
		}
	}
	if len(workspaces) == 0 {
		return proclib.WorkspaceEnv{}
	}
	return workspaces[len(workspaces)-1]
}

// ServiceName is the service's stable identity in an environment group. It is not a
// declared config field: it is read from the generative token the service puts in its
// own IMAGE.PORTS (${nki.service.<name>.port}:<container>) — that token both names the
// service and is what activates its exposure. Absent any nki port token (a plain
// non-generative NAOKIFILE) it falls back to the repo short name. This name keys the
// nki.service.<name>.* references, the Docker network alias, and the container name.
func ServiceName(ws proclib.WorkspaceEnv) string {
	specs, err := ws.Naoki.Image.ResolvedPorts()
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
	return ws.ShortName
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
func ServiceKeys(workspaces []proclib.WorkspaceEnv) []string {
	keys := make([]string, len(workspaces))
	for i, ws := range workspaces {
		keys[i] = ServiceName(ws)
	}
	return keys
}

// PublishedPort is a compose-style host:container mapping persisted for routing.
type PublishedPort struct {
	HostPort      int
	ContainerPort int
}

// ServiceBinding is the platform-assigned publish identity for one service in a
// group: a public route UUID (hostname), ephemeral host ports, and the slug used
// for NKI__SERVICE__* variable *names* and the internal network alias.
type ServiceBinding struct {
	Slug     string
	RouteID  string // endpoint id → {RouteID}.environments.{domain}
	PortSpec []naokifile.PortSpec
}

// AssignServiceBindings allocates, per workspace, the service identity (from its port
// token), container-only publish specs, and — only when the service declares an
// external `.port` token — a public route UUID. Host ports stay 0 so Docker assigns
// them at create time (avoids listen:0 → close → bind races on Desktop). NFile
// host:container host sides are ignored.
func AssignServiceBindings(workspaces []proclib.WorkspaceEnv) (map[string]ServiceBinding, error) {
	out := make(map[string]ServiceBinding, len(workspaces))
	for _, ws := range workspaces {
		name := ServiceName(ws)
		specs, err := ws.Naoki.Image.ResolvedPorts()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		assigned := make([]naokifile.PortSpec, 0, len(specs))
		for _, spec := range specs {
			proto := spec.Protocol
			if proto == "" {
				proto = "tcp"
			}
			assigned = append(assigned, naokifile.PortSpec{
				ContainerPort: spec.ContainerPort,
				HostPort:      0, // Docker ephemeral publish
				Protocol:      proto,
			})
		}
		var routeID string
		if _, routed := routedContainerPort(specs); routed {
			if routeID, err = newRouteID(); err != nil {
				return nil, fmt.Errorf("%s: route id: %w", name, err)
			}
		}
		out[name] = ServiceBinding{
			Slug:     name,
			RouteID:  routeID,
			PortSpec: assigned,
		}
	}
	return out, nil
}

func newRouteID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	// UUID v4
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// AssertHostPortBindingsUnique fails when two services request the same fixed host port.
func AssertHostPortBindingsUnique(workspaces []proclib.WorkspaceEnv) error {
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

// AssertUniqueContainerNames fails when two linked services resolve to the same
// identity (the ${nki.service.<name>.port} token name or, absent one, the repo short
// name) — an alias/name collision.
func AssertUniqueContainerNames(workspaces []proclib.WorkspaceEnv) error {
	seen := make(map[string]struct{}, len(workspaces))
	for _, ws := range workspaces {
		key := strings.TrimSpace(ServiceName(ws))
		if key == "" {
			return fmt.Errorf("environment boot: empty container name")
		}
		if _, dup := seen[key]; dup {
			return fmt.Errorf("environment boot: duplicate service identity %q (nki port-token name or repo name)", key)
		}
		seen[key] = struct{}{}
	}
	return nil
}

// PeerServiceEnv maps NAOKI_SERVICE_<NAME>_URL for every linked service, keyed by
// service name (the Docker network alias).
func PeerServiceEnv(workspaces []proclib.WorkspaceEnv) (map[string]string, error) {
	out := make(map[string]string, len(workspaces))
	for _, ws := range workspaces {
		name := ServiceName(ws)
		port, err := ws.Naoki.Image.PrimaryPort()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out[EnvVarForServiceURL(name)] = fmt.Sprintf("http://%s:%d", name, port)
	}
	return out, nil
}

// EnvVarForServiceURL names an inter-container URL env var for service key.
func EnvVarForServiceURL(serviceKey string) string {
	safe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(serviceKey), "-", "_"))
	return "NAOKI_SERVICE_" + safe + "_URL"
}

// NkiEndpointsFromBindings builds nki inputs: slug → variable *name* / net alias,
// container port → internal listen port (always emits net_*), and RouteID → public
// URL *value* when the service is externally routed (empty RouteID ⇒ net-only).
func NkiEndpointsFromBindings(bindings map[string]ServiceBinding) []NkiEndpoint {
	out := make([]NkiEndpoint, 0, len(bindings))
	for _, b := range bindings {
		if len(b.PortSpec) == 0 {
			continue
		}
		out = append(out, NkiEndpoint{
			Slug:          b.Slug,
			RouteID:       b.RouteID,
			ContainerPort: int(b.PortSpec[0].ContainerPort),
		})
	}
	return out
}

// HealthCheckPath derives the HTTP path used for environment readiness on the entry service.
func HealthCheckPath(ws proclib.WorkspaceEnv, port int) string {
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
