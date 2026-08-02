package environments

import (
	"testing"

	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestBuildEndpointViews_allPublished(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	endpoints := []domainenvironment.Endpoint{
		{ID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", ContainerName: "backend", HostPort: 8081, ContainerPort: 8081},
		{ID: "bbbbbbbb-cccc-4ddd-8eee-ffffffffffff", ContainerName: "frontend", HostPort: 8080, ContainerPort: 8080},
		{ID: "cccccccc-dddd-4eee-8fff-000000000000", ContainerName: "worker", HostPort: 8082, ContainerPort: 8082},
	}
	views := BuildEndpointViews(id, endpoints, "localhost", "http://127.0.0.1:8080")
	if len(views) != 3 {
		t.Fatalf("len(views) = %d", len(views))
	}
	for i, v := range views {
		if v.URL == "" {
			t.Fatalf("missing url for %+v", v)
		}
		want := "http://" + endpoints[i].ID + ".environments.localhost:8080"
		if v.URL != want {
			t.Fatalf("url[%d] = %q, want %q", i, v.URL, want)
		}
	}
	if !views[1].IsEntry {
		t.Fatalf("expected frontend entry, got %+v", views)
	}
}

func TestResolveRouteEndpoint_byRouteID(t *testing.T) {
	endpoints := []domainenvironment.Endpoint{
		{ID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", ContainerName: "backend", HostPort: 8081, ContainerPort: 8081},
		{ID: "bbbbbbbb-cccc-4ddd-8eee-ffffffffffff", ContainerName: "frontend", HostPort: 8080, ContainerPort: 8080},
	}
	got, ok := ResolveRouteEndpoint(endpoints, "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee")
	if !ok || got.ContainerName != "backend" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}

func TestPickEntryEndpoint_prefersFrontend(t *testing.T) {
	endpoints := []domainenvironment.Endpoint{
		{ContainerName: "platform-operations", HostPort: 1},
		{ContainerName: "customer-workspace", HostPort: 2},
		{ContainerName: "web-frontend", HostPort: 3},
	}
	got, ok := PickEntryEndpoint(endpoints)
	if !ok || got.ContainerName != "web-frontend" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}

func TestPickEntryEndpoint_fallbackLastWithoutFrontend(t *testing.T) {
	endpoints := OrderEndpointsEntryLast([]domainenvironment.Endpoint{
		{ContainerName: "platform-operations", HostPort: 1},
		{ContainerName: "identity", HostPort: 2},
		{ContainerName: "customer-workspace", HostPort: 3},
	}, "customer-workspace")
	got, ok := PickEntryEndpoint(endpoints)
	if !ok || got.ContainerName != "customer-workspace" {
		t.Fatalf("got %+v ok=%v want customer-workspace last", got, ok)
	}
}

func TestOrderEndpointsEntryLast_movesEntryToEnd(t *testing.T) {
	got := OrderEndpointsEntryLast([]domainenvironment.Endpoint{
		{ContainerName: "customer-workspace"},
		{ContainerName: "platform-operations"},
		{ContainerName: "identity"},
	}, "customer-workspace")
	if len(got) != 3 || got[2].ContainerName != "customer-workspace" {
		t.Fatalf("got %+v", got)
	}
	if got[0].ContainerName != "platform-operations" || got[1].ContainerName != "identity" {
		t.Fatalf("non-entry order changed unexpectedly: %+v", got)
	}
}
