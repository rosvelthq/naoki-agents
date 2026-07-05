package environments

import (
	"testing"

	envshared "naokiagents/service/core/application/library/environments"
)

func TestParseEnvironmentHost_rejectsApiHost(t *testing.T) {
	_, ok := envshared.ParseEnvironmentHost("127.0.0.1:8080", "localhost")
	if ok {
		t.Fatal("expected api host to be rejected")
	}
}

func TestParseEnvironmentHost_acceptsPortEnvironmentHost(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	host := "8080--" + id + ".environments.localhost:8080"
	parsed, ok := envshared.ParseEnvironmentHost(host, "localhost")
	if !ok {
		t.Fatal("expected ok")
	}
	if parsed.Port != 8080 || parsed.EnvironmentID != id {
		t.Fatalf("parsed = %+v", parsed)
	}
}

func TestParseEnvironmentHost_rejectsLegacyDottedHost(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	if _, ok := envshared.ParseEnvironmentHost("8080."+id+".environments.localhost:8080", "localhost"); ok {
		t.Fatal("expected legacy dotted host to be rejected")
	}
}
