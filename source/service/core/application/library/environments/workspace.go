package environments

import (
	"fmt"
	"strings"

	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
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

// ServiceKeys returns inter-service aliases (repo short names) in link order.
func ServiceKeys(workspaces []proclib.WorkspaceEnv) []string {
	keys := make([]string, len(workspaces))
	for i, ws := range workspaces {
		keys[i] = ws.ShortName
	}
	return keys
}

// PublishedPort is a compose-style host:container mapping persisted for routing.
type PublishedPort struct {
	HostPort      int
	ContainerPort int
}

// AssertEnvironmentPortsPublished requires explicit host:container mappings for every IMAGE.PORTS entry.
func AssertEnvironmentPortsPublished(workspaces []proclib.WorkspaceEnv) error {
	for _, ws := range workspaces {
		specs, err := ws.Naoki.Image.ResolvedPorts()
		if err != nil {
			return fmt.Errorf("%s: %w", ws.ShortName, err)
		}
		for _, spec := range specs {
			if spec.HostPort == 0 {
				return fmt.Errorf(
					"environment boot: %s IMAGE.PORTS must publish host:container (compose); container port %d is not published",
					ws.ShortName, spec.ContainerPort,
				)
			}
		}
	}
	return nil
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

// AssertUniqueContainerNames fails when two linked repos share the same short name.
func AssertUniqueContainerNames(workspaces []proclib.WorkspaceEnv) error {
	seen := make(map[string]struct{}, len(workspaces))
	for _, ws := range workspaces {
		key := strings.TrimSpace(ws.ShortName)
		if key == "" {
			return fmt.Errorf("environment boot: empty container name")
		}
		if _, dup := seen[key]; dup {
			return fmt.Errorf("environment boot: duplicate container name %q", key)
		}
		seen[key] = struct{}{}
	}
	return nil
}

// PeerServiceEnv maps NAOKI_SERVICE_<KEY>_URL for every linked service.
func PeerServiceEnv(workspaces []proclib.WorkspaceEnv) (map[string]string, error) {
	out := make(map[string]string, len(workspaces))
	for _, ws := range workspaces {
		port, err := ws.Naoki.Image.PrimaryPort()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ws.ShortName, err)
		}
		out[EnvVarForServiceURL(ws.ShortName)] = fmt.Sprintf("http://%s:%d", ws.ShortName, port)
	}
	return out, nil
}

// EnvVarForServiceURL names an inter-container URL env var for service key.
func EnvVarForServiceURL(serviceKey string) string {
	safe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(serviceKey), "-", "_"))
	return "NAOKI_SERVICE_" + safe + "_URL"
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
