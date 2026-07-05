package environments

import (
	"testing"

	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestBuildEndpointViews_allPublished(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	endpoints := []domainenvironment.Endpoint{
		{ContainerName: "backend", HostPort: 8081, ContainerPort: 8081},
		{ContainerName: "frontend", HostPort: 8080, ContainerPort: 8080},
		{ContainerName: "worker", HostPort: 8082, ContainerPort: 8082},
	}
	views := BuildEndpointViews(id, endpoints, "localhost", "http://127.0.0.1:8080")
	if len(views) != 3 {
		t.Fatalf("len(views) = %d", len(views))
	}
	for _, v := range views {
		if v.URL == "" {
			t.Fatalf("missing url for %+v", v)
		}
	}
	if !views[1].IsEntry {
		t.Fatalf("expected frontend entry, got %+v", views)
	}
}

func TestResolveRouteEndpoint_byHostPort(t *testing.T) {
	endpoints := []domainenvironment.Endpoint{
		{ContainerName: "backend", HostPort: 8081, ContainerPort: 8081},
		{ContainerName: "frontend", HostPort: 8080, ContainerPort: 8080},
	}
	got, ok := ResolveRouteEndpoint(endpoints, 8081)
	if !ok || got.ContainerName != "backend" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}
