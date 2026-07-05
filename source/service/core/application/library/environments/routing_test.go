package environments

import "testing"

func TestPublicHostAndURL(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	got := PublicURL(8080, id, "localhost", "http://127.0.0.1:8080")
	want := "http://8080--01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a.environments.localhost:8080"
	if got != want {
		t.Fatalf("PublicURL() = %q, want %q", got, want)
	}
}

func TestParseEnvironmentHost(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	host := "8080--" + id + ".environments.localhost:8080"
	parsed, ok := ParseEnvironmentHost(host, "localhost")
	if !ok {
		t.Fatal("expected parse ok")
	}
	if parsed.Port != 8080 || parsed.EnvironmentID != id {
		t.Fatalf("parsed = %+v", parsed)
	}
}

func TestParseEnvironmentHost_rejectsLegacyDottedHost(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	if _, ok := ParseEnvironmentHost("8080."+id+".environments.localhost:8080", "localhost"); ok {
		t.Fatal("expected legacy dotted host to be rejected")
	}
}

func TestParseEnvironmentHost_rejectsLegacyContainerHost(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	host := "backend.8080." + id + ".environments.localhost:8080"
	if _, ok := ParseEnvironmentHost(host, "localhost"); ok {
		t.Fatal("expected legacy container host to be rejected")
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

func TestPublicDevOrigins(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	hostname := PublicDevOriginHostname(10001, id, "localhost")
	wantHost := "10001--" + id + ".environments.localhost"
	if hostname != wantHost {
		t.Fatalf("hostname = %q, want %q", hostname, wantHost)
	}
	hostPort := PublicDevOriginHost(10001, id, "localhost", "https://127.0.0.1:8080")
	wantHostPort := wantHost + ":8080"
	if hostPort != wantHostPort {
		t.Fatalf("hostPort = %q, want %q", hostPort, wantHostPort)
	}
}
