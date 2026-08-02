package environments

import (
	"strings"
	"testing"

	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/naokifile"
)

func TestAssertHostPortBindingsUnique_conflict(t *testing.T) {
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "backend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"8080:8080"}}}},
		{ShortName: "frontend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"8080:8080"}}}},
	}
	err := AssertHostPortBindingsUnique(workspaces)
	if err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("expected conflict error, got %v", err)
	}
}

func TestAssignServiceBindings_ignoresNFileHostAndDedups(t *testing.T) {
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "Hola123", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"10001:3000"}}}},
		{ShortName: "Hola1234", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"10001:3000"}}}},
	}
	got, err := AssignServiceBindings(workspaces)
	if err != nil {
		t.Fatalf("AssignServiceBindings: %v", err)
	}
	a := got["Hola123"]
	b := got["Hola1234"]
	if a.RouteID == "" || b.RouteID == "" || a.RouteID == b.RouteID {
		t.Fatalf("route ids = %q/%q", a.RouteID, b.RouteID)
	}
	if len(a.PortSpec) != 1 || len(b.PortSpec) != 1 {
		t.Fatalf("ports %#v %#v", a.PortSpec, b.PortSpec)
	}
	if a.PortSpec[0].HostPort != 0 || b.PortSpec[0].HostPort != 0 {
		t.Fatalf("host ports should be 0 for Docker assign, got %d/%d", a.PortSpec[0].HostPort, b.PortSpec[0].HostPort)
	}
	if a.PortSpec[0].ContainerPort != 3000 || b.PortSpec[0].ContainerPort != 3000 {
		t.Fatalf("container ports = %d/%d", a.PortSpec[0].ContainerPort, b.PortSpec[0].ContainerPort)
	}
}

func TestAssignServiceBindings_containerOnly(t *testing.T) {
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "web", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"3000"}}}},
	}
	got, err := AssignServiceBindings(workspaces)
	if err != nil {
		t.Fatalf("AssignServiceBindings: %v", err)
	}
	b := got["web"]
	if b.RouteID == "" || len(b.PortSpec) != 1 || b.PortSpec[0].ContainerPort != 3000 || b.PortSpec[0].HostPort != 0 {
		t.Fatalf("got %#v", b)
	}
}

func TestServiceName_fromPortToken(t *testing.T) {
	// The port token names the service; the repo short name is irrelevant.
	declared := proclib.WorkspaceEnv{
		ShortName: "nsb-web-frontend",
		Naoki:     naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.web.port}:3000"}}},
	}
	if got := ServiceName(declared); got != "web" {
		t.Fatalf("name from port token = %q, want web", got)
	}
	// No nki token → fall back to repo short name.
	fallback := proclib.WorkspaceEnv{ShortName: "nsb-web-frontend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"3000"}}}}
	if got := ServiceName(fallback); got != "nsb-web-frontend" {
		t.Fatalf("fallback = %q, want repo short name", got)
	}
}

func TestAssignServiceBindings_keysByPortTokenName(t *testing.T) {
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "nsb-web-frontend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.web.port}:3000"}}}},
	}
	got, err := AssignServiceBindings(workspaces)
	if err != nil {
		t.Fatalf("AssignServiceBindings: %v", err)
	}
	b, ok := got["web"]
	if !ok {
		t.Fatalf("binding should be keyed by port-token name; got keys %v", keysOf(got))
	}
	if b.Slug != "web" || b.RouteID == "" || b.PortSpec[0].ContainerPort != 3000 {
		t.Fatalf("got %#v", b)
	}
}

func TestAssignServiceBindings_netPortOnlyIsNotRouted(t *testing.T) {
	// A service that declares only .net_port is internal-only: identity yes, route no.
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "repo-x", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.worker.net_port}:9000"}}}},
	}
	got, err := AssignServiceBindings(workspaces)
	if err != nil {
		t.Fatalf("AssignServiceBindings: %v", err)
	}
	b, ok := got["worker"]
	if !ok {
		t.Fatalf("binding should be keyed by port-token name; got keys %v", keysOf(got))
	}
	if b.RouteID != "" {
		t.Fatalf("net_port-only service should not be routed, got RouteID %q", b.RouteID)
	}
	if b.PortSpec[0].ContainerPort != 9000 {
		t.Fatalf("container port = %d, want 9000", b.PortSpec[0].ContainerPort)
	}
}

func TestAssertUniqueContainerNames_portTokenCollision(t *testing.T) {
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "repo-a", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.api.port}:3000"}}}},
		{ShortName: "repo-b", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.api.port}:4000"}}}},
	}
	if err := AssertUniqueContainerNames(workspaces); err == nil || !strings.Contains(err.Error(), "duplicate service identity") {
		t.Fatalf("expected duplicate identity error, got %v", err)
	}
}

func keysOf(m map[string]ServiceBinding) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
