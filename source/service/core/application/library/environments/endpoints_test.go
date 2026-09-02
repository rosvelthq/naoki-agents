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
		want := "http://" + RouteHostLabel(endpoints[i].ID) + ".environments.localhost:8080"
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

func TestOrderEndpointsEntryLast_keepsSiblingFacesWhenNamedBySlug(t *testing.T) {
	// Platform SoT: each ${nki.service.<slug>.port} face is its own endpoint row
	// (UUID route). ContainerName must be the slug — using the Boot key for every
	// face collapses siblings in OrderEndpointsEntryLast and breaks UNIQUE
	// (environment_id, container_name, host_port) when they share one publish.
	got := OrderEndpointsEntryLast([]domainenvironment.Endpoint{
		{ID: "landing", ContainerName: "acme-site-landing", HostPort: 18001, ContainerPort: 8080},
		{ID: "pro", ContainerName: "acme-site-pro", HostPort: 18001, ContainerPort: 8080},
		{ID: "red", ContainerName: "acme-site-red", HostPort: 18001, ContainerPort: 8080},
	}, "acme-site-landing")
	if len(got) != 3 {
		t.Fatalf("len=%d want 3", len(got))
	}
	if got[2].ID != "landing" || got[0].ID != "pro" || got[1].ID != "red" {
		t.Fatalf("got %+v", got)
	}
	views := BuildEndpointViews("env", got, "stage.rosvelt.com", "https://app.rosvelt.com")
	if len(views) != 3 {
		t.Fatalf("views=%d", len(views))
	}
	entryCount := 0
	for _, v := range views {
		if v.IsEntry {
			entryCount++
		}
		if v.URL == "" {
			t.Fatalf("missing public URL for %+v", v)
		}
	}
	if entryCount != 1 {
		t.Fatalf("IsEntry count=%d want 1", entryCount)
	}
}
