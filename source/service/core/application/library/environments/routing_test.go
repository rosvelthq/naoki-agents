package environments

import (
	"strings"
	"testing"
)

func TestPublicHostAndURL(t *testing.T) {
	routeID := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	got := PublicURL(routeID, "localhost", "http://127.0.0.1:8080")
	want := "http://" + RouteHostLabel(routeID) + ".environments.localhost:8080"
	if got != want {
		t.Fatalf("PublicURL() = %q, want %q", got, want)
	}
	if strings.Contains(got, routeID) {
		t.Fatalf("public URL must not contain raw UUID: %q", got)
	}
}

func TestParseEnvironmentHost(t *testing.T) {
	routeID := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	host := routeID + ".environments.localhost:8080"
	parsed, ok := ParseEnvironmentHost(host, "localhost")
	if !ok {
		t.Fatal("expected parse ok")
	}
	if parsed.RouteID != routeID {
		t.Fatalf("parsed = %+v", parsed)
	}
}

func TestParseEnvironmentHost_rejectsLegacyDottedHost(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	if _, ok := ParseEnvironmentHost("8080."+id+".environments.localhost:8080", "localhost"); ok {
		t.Fatal("expected legacy dotted host to be rejected")
	}
}

func TestParseEnvironmentHost_rejectsSlugHost(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	host := "web--" + id + ".environments.localhost:8080"
	if _, ok := ParseEnvironmentHost(host, "localhost"); ok {
		t.Fatal("expected slug--env host to be rejected")
	}
}

func TestSessionCORSOriginsFromBaseURL(t *testing.T) {
	origins := SessionCORSOriginsFromBaseURL("http://127.0.0.1:8080")
	found := false
	for _, o := range origins {
		if o == "http://127.0.0.1:8080" {
			found = true
		}
		if o == "http://evil.example" {
			t.Fatal("unexpected origin")
		}
	}
	if !found {
		t.Fatalf("expected API origin in %v", origins)
	}
}
