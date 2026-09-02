package environments

import (
	"strings"
	"testing"
)

func TestRouteHostLabel_noHyphensAndRoundTrip(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	label := RouteHostLabel(id)
	if label == "" || strings.Contains(label, "-") || strings.Contains(label, ".") {
		t.Fatalf("label = %q", label)
	}
	if len(label) != 26 {
		t.Fatalf("len(label)=%d want 26", len(label))
	}
	got, ok := parseRouteHostLabel(label)
	if !ok || got != id {
		t.Fatalf("decode = %q ok=%v want %q", got, ok, id)
	}
	parsed, ok := ParseEnvironmentHost(label+".environments.localhost:8080", "localhost")
	if !ok || parsed.RouteID != id {
		t.Fatalf("parse crockford host = %+v ok=%v", parsed, ok)
	}
}

func TestParseEnvironmentHost_acceptsLegacyUUIDLabel(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	parsed, ok := ParseEnvironmentHost(id+".environments.localhost:8080", "localhost")
	if !ok || parsed.RouteID != id {
		t.Fatalf("legacy uuid host = %+v ok=%v", parsed, ok)
	}
}
