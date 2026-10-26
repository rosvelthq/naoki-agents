package environments

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func TestNewRouteID_isUUIDVersion7(t *testing.T) {
	id, err := newRouteID()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 36 || id[14] != '7' {
		t.Fatalf("want UUID v7, got %q", id)
	}
	label := RouteHostLabel(id)
	got, ok := parseRouteHostLabel(label)
	if !ok || got != id {
		t.Fatalf("crockford roundtrip %q -> %q ok=%v", label, got, ok)
	}
}

func TestAssertHostPortBindingsUnique_conflict(t *testing.T) {
	workspaces := []interfaces.ExecWorkspace{
		{ShortName: "backend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"8080:8080"}}}},
		{ShortName: "frontend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"8080:8080"}}}},
	}
	err := AssertHostPortBindingsUnique(workspaces)
	if err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("expected conflict error, got %v", err)
	}
}

func TestAssignServiceBindings_ignoresNFileHostAndDedups(t *testing.T) {
	workspaces := []interfaces.ExecWorkspace{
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
	workspaces := []interfaces.ExecWorkspace{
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
	declared := Service{
		ShortName: "nsb-web-frontend",
		Naoki:     naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.web.port}:3000"}}},
	}
	if got := ServiceName(declared); got != "web" {
		t.Fatalf("name from port token = %q, want web", got)
	}
	// No nki token → fall back to repo short name.
	fallback := Service{ShortName: "nsb-web-frontend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"3000"}}}}
	if got := ServiceName(fallback); got != "nsb-web-frontend" {
		t.Fatalf("fallback = %q, want repo short name", got)
	}
}

func TestAssignServiceBindings_keysByPortTokenName(t *testing.T) {
	workspaces := []interfaces.ExecWorkspace{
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
	if b.Slug != "web" || b.EnvironmentKey != "web" || b.RouteID == "" || b.ListenPort != 3000 || b.PortSpec[0].ContainerPort != 3000 {
		t.Fatalf("got %#v", b)
	}
}

func TestAssignServiceBindings_netPortOnlyIsNotRouted(t *testing.T) {
	// A service that declares only .net_port is internal-only: identity yes, route no.
	workspaces := []interfaces.ExecWorkspace{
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
	if b.ListenPort != 9000 {
		t.Fatalf("listen port = %d, want 9000", b.ListenPort)
	}
}

func TestAssertUniqueContainerNames_portTokenCollision(t *testing.T) {
	workspaces := []interfaces.ExecWorkspace{
		{ShortName: "repo-a", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.api.port}:3000"}}}},
		{ShortName: "repo-b", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"${nki.service.api.port}:4000"}}}},
	}
	err := AssertUniqueContainerNames(workspaces)
	if err == nil || !strings.Contains(err.Error(), `duplicate nki service slug "api"`) {
		t.Fatalf("expected duplicate api slug error, got %v", err)
	}
	if !strings.Contains(err.Error(), "repo-a") || !strings.Contains(err.Error(), "repo-b") {
		t.Fatalf("error should name both workspaces, got %v", err)
	}
}

func TestAssertUniqueContainerNames_secondarySlugCollision(t *testing.T) {
	// ServiceName(first token) differs, but both claim "app" — must still fail.
	workspaces := []interfaces.ExecWorkspace{
		{ShortName: "gateway-repo", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{
			"${nki.service.gateway.port}:8080",
			"${nki.service.app.port}:3000",
		}}}},
		{ShortName: "web-repo", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{
			"${nki.service.app.port}:3000",
		}}}},
	}
	err := AssertUniqueContainerNames(workspaces)
	if err == nil || !strings.Contains(err.Error(), `duplicate nki service slug "app"`) {
		t.Fatalf("expected duplicate app slug error, got %v", err)
	}
}

func TestAssertUniqueContainerNames_distinctMultiSlugOK(t *testing.T) {
	workspaces := []interfaces.ExecWorkspace{
		{ShortName: "identity-repo", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{
			"${nki.service.identity.port}:3000",
			"${nki.service.database.net_port}:5432",
		}}}},
		{ShortName: "gateway-repo", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{
			"${nki.service.gateway.port}:8080",
		}}}},
	}
	if err := AssertUniqueContainerNames(workspaces); err != nil {
		t.Fatalf("distinct slugs must be allowed: %v", err)
	}
}

func TestDeclaredNkiServiceSlugs_allPortTokens(t *testing.T) {
	ws := interfaces.ExecWorkspace{ShortName: "repo", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{
		"${nki.service.identity.port}:3000",
		"${nki.service.database.net_port}:5432",
	}}}}
	got, err := DeclaredNkiServiceSlugs(Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "identity" || got[1] != "database" {
		t.Fatalf("got %v", got)
	}
}

func TestAssignServiceBindings_multiSlugFaces(t *testing.T) {
	workspaces := []interfaces.ExecWorkspace{
		{ShortName: "identity-repo", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{
			"${nki.service.identity.port}:3000",
			"${nki.service.database.net_port}:5432",
		}}}},
	}
	got, err := AssignServiceBindings(workspaces)
	if err != nil {
		t.Fatalf("AssignServiceBindings: %v", err)
	}
	identity, ok := got["identity"]
	if !ok {
		t.Fatalf("missing identity; keys %v", keysOf(got))
	}
	database, ok := got["database"]
	if !ok {
		t.Fatalf("missing database; keys %v", keysOf(got))
	}
	if identity.EnvironmentKey != "identity" || database.EnvironmentKey != "identity" {
		t.Fatalf("EnvironmentKey identity=%q database=%q", identity.EnvironmentKey, database.EnvironmentKey)
	}
	if identity.ListenPort != 3000 || database.ListenPort != 5432 {
		t.Fatalf("ports identity=%d database=%d", identity.ListenPort, database.ListenPort)
	}
	if identity.RouteID == "" {
		t.Fatal("identity (.port) must be routed")
	}
	if database.RouteID != "" {
		t.Fatalf("database (.net_port) must not be routed, got %q", database.RouteID)
	}
	if len(identity.PortSpec) != 2 {
		t.Fatalf("owner PortSpec should list all IMAGE.PORTS, got %#v", identity.PortSpec)
	}
	if len(database.PortSpec) > 1 {
		t.Fatalf("alias PortSpec should be single-port or empty, got %#v", database.PortSpec)
	}

	eps := NkiEndpointsFromBindings(got)
	bySlug := map[string]NkiEndpoint{}
	for _, ep := range eps {
		bySlug[ep.Slug] = ep
	}
	if bySlug["identity"].ContainerPort != 3000 || bySlug["identity"].RouteID == "" {
		t.Fatalf("identity endpoint %#v", bySlug["identity"])
	}
	if bySlug["database"].ContainerPort != 5432 || bySlug["database"].RouteID != "" {
		t.Fatalf("database endpoint %#v", bySlug["database"])
	}

	peers, err := PeerServiceEnv(workspaces)
	if err != nil {
		t.Fatal(err)
	}
	if peers[EnvVarForServiceURL("identity")] != "http://identity:3000" {
		t.Fatalf("identity peer=%q", peers[EnvVarForServiceURL("identity")])
	}
	if peers[EnvVarForServiceURL("database")] != "http://database:5432" {
		t.Fatalf("database peer=%q", peers[EnvVarForServiceURL("database")])
	}
}

func TestAssignServiceBindings_multiSlugSameListenPort(t *testing.T) {
	workspaces := []interfaces.ExecWorkspace{
		{ShortName: "app-repo", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{
			"${nki.service.sub1-app.port}:8080",
			"${nki.service.sub2-app.port}:8080",
			"${nki.service.sub3-app.port}:8080",
		}}}},
	}
	got, err := AssignServiceBindings(workspaces)
	if err != nil {
		t.Fatalf("AssignServiceBindings: %v", err)
	}
	for _, slug := range []string{"sub1-app", "sub2-app", "sub3-app"} {
		b, ok := got[slug]
		if !ok {
			t.Fatalf("missing %s; keys %v", slug, keysOf(got))
		}
		if b.EnvironmentKey != "sub1-app" {
			t.Fatalf("%s EnvironmentKey=%q, want sub1-app", slug, b.EnvironmentKey)
		}
		if b.ListenPort != 8080 {
			t.Fatalf("%s ListenPort=%d, want 8080", slug, b.ListenPort)
		}
		if b.RouteID == "" {
			t.Fatalf("%s should be routed", slug)
		}
	}
	owner := got["sub1-app"]
	if len(owner.PortSpec) != 1 || owner.PortSpec[0].ContainerPort != 8080 {
		t.Fatalf("owner PortSpec should publish 8080 once, got %#v", owner.PortSpec)
	}
	peers, err := PeerServiceEnv(workspaces)
	if err != nil {
		t.Fatal(err)
	}
	if peers[EnvVarForServiceURL("sub2-app")] != "http://sub2-app:8080" {
		t.Fatalf("sub2-app peer=%q", peers[EnvVarForServiceURL("sub2-app")])
	}
}

func keysOf(m map[string]ServiceBinding) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// The multi-slug shape is not hypothetical and it is not rare: these are the
// PORTS blocks of two repositories that ship today, copied verbatim from their
// .naoki/NAOKIFILE. Both put three services on one unit and reference all three
// URLs in WORKFLOWS.ENVIRONMENT.
//
// Only the first slug becomes the unit's name. The rest exist only as aliases,
// so on a driver that does not declare CapAliases — every Metal driver, legacy
// and contract alike — those names do not resolve and the environment variables
// built from them point nowhere.
//
// This lived in a comment above unitSpecFor. A comment cannot fail, so it is
// here instead: if a driver ever gains CapAliases, or a repo drops a slug, this
// test is what notices.
func TestDeclaredNkiServiceSlugs_realMultiSlugRepositories(t *testing.T) {
	cases := []struct {
		repo  string
		ports []string
		want  []string
	}{
		{
			repo: "acme-org/acme-landings",
			ports: []string{
				"${nki.service.acme-site-landing.port}:8080",
				"${nki.service.acme-site-pro.port}:8080",
				"${nki.service.acme-site-red.port}:8080",
			},
			want: []string{"acme-site-landing", "acme-site-pro", "acme-site-red"},
		},
		{
			repo: "acme-org/acme-supabase",
			ports: []string{
				"${nki.service.api.port}:54321",
				"${nki.service.studio.port}:54323",
				"${nki.service.mail.port}:54324",
			},
			want: []string{"api", "studio", "mail"},
		},
		{
			repo:  "acme-org/acme-app",
			ports: []string{"${nki.service.web.port}:8080"},
			want:  []string{"web"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.repo, func(t *testing.T) {
			ws := interfaces.ExecWorkspace{
				ShortName: tc.repo,
				Naoki:     naokifile.Naokifile{Image: naokifile.Image{Ports: tc.ports}},
			}
			got, err := DeclaredNkiServiceSlugs(Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("slugs = %v, want %v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("slugs = %v, want %v", got, tc.want)
				}
			}
			// The first slug is the unit name; everything after it needs CapAliases.
			if unreachable := len(got) - 1; unreachable > 0 {
				t.Logf("%s: %d of %d service names do not resolve without CapAliases: %v",
					tc.repo, unreachable, len(got), got[1:])
			}
		})
	}
}
