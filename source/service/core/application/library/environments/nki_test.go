package environments

import (
	"reflect"
	"testing"
)

const (
	nkiRouteAPI = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	nkiRouteWeb = "bbbbbbbb-cccc-4ddd-8eee-ffffffffffff"
	nkiBaseURL  = "https://naoki.localhost:8080"
)

func newTestNki() *NkiResolver {
	return NewNkiResolver("localhost", nkiBaseURL, "preview", []NkiEndpoint{
		{Slug: "api", RouteID: nkiRouteAPI, ContainerPort: 8000},
		{Slug: "web-admin", RouteID: nkiRouteWeb, ContainerPort: 3000},
		{Slug: "worker", RouteID: "", ContainerPort: 0}, // no route → skipped
	})
}

func TestNkiResolver_FlattenPerGroup(t *testing.T) {
	got := newTestNki().Flatten()
	want := map[string]string{
		"NKI__SERVICE__API__URL":            "https://" + nkiRouteAPI + ".environments.localhost:8080",
		"NKI__SERVICE__API__HOST":           nkiRouteAPI + ".environments.localhost",
		"NKI__SERVICE__API__PORT":           "8080",
		"NKI__SERVICE__API__NET_URL":        "http://api:8000",
		"NKI__SERVICE__API__NET_HOST":       "api",
		"NKI__SERVICE__API__NET_PORT":       "8000",
		"NKI__SERVICE__WEB_ADMIN__URL":      "https://" + nkiRouteWeb + ".environments.localhost:8080",
		"NKI__SERVICE__WEB_ADMIN__HOST":     nkiRouteWeb + ".environments.localhost",
		"NKI__SERVICE__WEB_ADMIN__PORT":     "8080",
		"NKI__SERVICE__WEB_ADMIN__NET_URL":  "http://web-admin:3000",
		"NKI__SERVICE__WEB_ADMIN__NET_HOST": "web-admin",
		"NKI__SERVICE__WEB_ADMIN__NET_PORT": "3000",
		"NKI__TARGET":                       "preview",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("flatten mismatch:\n got=%#v\nwant=%#v", got, want)
	}
}

func TestNkiResolver_FlattenSkipsZeroPort(t *testing.T) {
	got := newTestNki().Flatten()
	for k := range got {
		if k == "NKI__SERVICE__WORKER__URL" || k == "NKI__SERVICE__WORKER__NET_URL" {
			t.Fatalf("zero-port slug leaked into flatten: %s", k)
		}
	}
}

// A service with a container port but no route (internal-only, declared via .net_port)
// gets NET_* vars but no public URL/HOST/PORT.
func TestNkiResolver_NetOnlyWithoutRoute(t *testing.T) {
	r := NewNkiResolver("localhost", nkiBaseURL, "preview", []NkiEndpoint{
		{Slug: "db", RouteID: "", ContainerPort: 5432},
	})
	got := r.Flatten()
	if got["NKI__SERVICE__DB__NET_URL"] != "http://db:5432" {
		t.Fatalf("net_url = %q, want http://db:5432", got["NKI__SERVICE__DB__NET_URL"])
	}
	if got["NKI__SERVICE__DB__NET_HOST"] != "db" || got["NKI__SERVICE__DB__NET_PORT"] != "5432" {
		t.Fatalf("net_host/net_port = %q/%q", got["NKI__SERVICE__DB__NET_HOST"], got["NKI__SERVICE__DB__NET_PORT"])
	}
	for _, k := range []string{"NKI__SERVICE__DB__URL", "NKI__SERVICE__DB__HOST", "NKI__SERVICE__DB__PORT"} {
		if _, ok := got[k]; ok {
			t.Fatalf("internal-only service must not expose %s", k)
		}
	}
}

func TestNkiResolver_UsesProviderPublicEndpoint(t *testing.T) {
	r := NewNkiResolver("", "", "development", []NkiEndpoint{{
		Slug:          "api",
		RouteID:       nkiRouteAPI,
		ContainerPort: 8000,
		PublicURL:     "http://" + nkiRouteAPI + ".service.localhost:12000",
		PublicHost:    nkiRouteAPI + ".service.localhost",
		PublicPort:    12000,
	}})
	got := r.Flatten()
	if got["NKI__SERVICE__API__URL"] != "http://"+nkiRouteAPI+".service.localhost:12000" {
		t.Fatalf("provider URL=%q", got["NKI__SERVICE__API__URL"])
	}
	if got["NKI__SERVICE__API__HOST"] != nkiRouteAPI+".service.localhost" || got["NKI__SERVICE__API__PORT"] != "12000" {
		t.Fatalf("provider host/port=%q/%q", got["NKI__SERVICE__API__HOST"], got["NKI__SERVICE__API__PORT"])
	}
	if got["NKI__SERVICE__API__NET_URL"] != "http://api:8000" {
		t.Fatalf("provider endpoint changed internal URL=%q", got["NKI__SERVICE__API__NET_URL"])
	}
}

func TestParseNkiServiceRef(t *testing.T) {
	cases := []struct {
		in, name, field string
		ok              bool
	}{
		{"${nki.service.web.port}", "web", "port", true},
		{"${nki.service.web-admin.net_url}", "web-admin", "net_url", true},
		{"${nki.service.api.port:-8080}", "api", "port", true},
		{"$nki.service.api.net_port", "api", "net_port", true},
		{"${NKI__SERVICE__WEB_ADMIN__NET_PORT}", "web-admin", "net_port", true},
		{"3000", "", "", false},
		{"${DB_HOST}", "", "", false},
	}
	for _, c := range cases {
		name, field, ok := ParseNkiServiceRef(c.in)
		if ok != c.ok || name != c.name || field != c.field {
			t.Fatalf("ParseNkiServiceRef(%q) = (%q,%q,%v), want (%q,%q,%v)", c.in, name, field, ok, c.name, c.field, c.ok)
		}
	}
}

func TestNkiResolver_FlattenOmitsPortWithoutEdge(t *testing.T) {
	r := NewNkiResolver("localhost", "", "development", []NkiEndpoint{
		{Slug: "api", RouteID: nkiRouteAPI, ContainerPort: 8000},
	})
	got := r.Flatten()
	if _, ok := got["NKI__SERVICE__API__PORT"]; ok {
		t.Fatalf("PORT should be omitted when the base URL has no edge port: %v", got)
	}
	if got["NKI__SERVICE__API__URL"] != "https://"+nkiRouteAPI+".environments.localhost" {
		t.Fatalf("url without edge port = %q", got["NKI__SERVICE__API__URL"])
	}
}

func TestFlattenNkiSugar(t *testing.T) {
	cases := []struct{ in, want string }{
		{"${nki.service.api.url}", "${NKI__SERVICE__API__URL}"},
		{"${nki.service.web-admin.net_url}", "${NKI__SERVICE__WEB_ADMIN__NET_URL}"},
		{"${nki.service.api.url:-http://localhost}", "${NKI__SERVICE__API__URL:-http://localhost}"},
		{"$nki.target", "$NKI__TARGET"},
		{"--port $nki.service.api.net_port", "--port $NKI__SERVICE__API__NET_PORT"},
		{"${nki.meta.ticket_id}", "${NKI__META__TICKET_ID}"},
		{"${nki.meta.branch_base}", "${NKI__META__BRANCH_BASE}"},
		{"${nki.meta.branch_head}", "${NKI__META__BRANCH_HEAD}"},
		{"$nki.meta.ticket_id", "$NKI__META__TICKET_ID"},
		{"http://x/nki.thing", "http://x/nki.thing"}, // not $-anchored → untouched
		{"postgres://u:p@db:5432/app", "postgres://u:p@db:5432/app"},
	}
	for _, c := range cases {
		if got := FlattenNkiSugar(c.in); got != c.want {
			t.Errorf("FlattenNkiSugar(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNkiResolver_ResolveValue(t *testing.T) {
	r := newTestNki()
	cases := []struct{ in, want string }{
		{"${nki.service.api.url}", "https://" + nkiRouteAPI + ".environments.localhost:8080"},
		{"${nki.service.api.net_host}", "api"},
		{"DB=${nki.service.web-admin.net_url}", "DB=http://web-admin:3000"},
		{"${nki.service.api.port}", "8080"},
		{"${NKI__SERVICE__API__NET_PORT}", "8000"},                       // canonical also resolves
		{"${nki.service.ghost.url:-http://fallback}", "http://fallback"}, // unknown slug → default
	}
	for _, c := range cases {
		if got := r.resolveValue(c.in); got != c.want {
			t.Errorf("resolveValue(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNkiResolver_ResolveValueUnknownPreserved(t *testing.T) {
	r := newTestNki()
	got := r.resolveValue("${nki.service.ghost.url} tail")
	if got != "${NKI__SERVICE__GHOST__URL} tail" {
		t.Fatalf("unknown token should survive verbatim, got %q", got)
	}
}

func TestApplyNkiEnv(t *testing.T) {
	r := newTestNki()
	env := map[string]string{
		"API_URL":  "${nki.service.api.url}",
		"DB_HOST":  "${nki.service.web-admin.net_host}",
		"EXPLICIT": "keep-me",
	}
	ApplyNkiEnv(env, r)
	if env["API_URL"] != "https://"+nkiRouteAPI+".environments.localhost:8080" {
		t.Errorf("API_URL = %q", env["API_URL"])
	}
	if env["DB_HOST"] != "web-admin" {
		t.Errorf("DB_HOST = %q", env["DB_HOST"])
	}
	if env["NKI__SERVICE__API__NET_URL"] != "http://api:8000" {
		t.Errorf("injected NET_URL = %q", env["NKI__SERVICE__API__NET_URL"])
	}
	if env["NKI__TARGET"] != "preview" {
		t.Errorf("injected NKI__TARGET = %q", env["NKI__TARGET"])
	}
	if env["EXPLICIT"] != "keep-me" {
		t.Errorf("explicit var clobbered: %q", env["EXPLICIT"])
	}
}

func TestApplyNkiEnv_DoesNotOverwriteExplicit(t *testing.T) {
	r := newTestNki()
	env := map[string]string{"NKI__TARGET": "custom"}
	ApplyNkiEnv(env, r)
	if env["NKI__TARGET"] != "custom" {
		t.Fatalf("explicit NKI__TARGET overwritten: %q", env["NKI__TARGET"])
	}
}

func TestNkiResolver_NilSafe(t *testing.T) {
	var r *NkiResolver
	if m := r.Flatten(); m != nil {
		t.Fatalf("nil resolver Flatten = %v, want nil", m)
	}
	if got := r.resolveValue("${nki.service.api.url}"); got != "${nki.service.api.url}" {
		t.Fatalf("nil resolver mutated input: %q", got)
	}
	env := map[string]string{"X": "${nki.service.api.url}"}
	ApplyNkiEnv(env, nil)
	if env["X"] != "${nki.service.api.url}" {
		t.Fatalf("nil resolver ApplyNkiEnv mutated env: %q", env["X"])
	}
}

func TestNkiResolver_TargetVariants(t *testing.T) {
	for _, target := range []string{"development", "preview", "production"} {
		r := NewNkiResolver("localhost", nkiBaseURL, target, []NkiEndpoint{
			{Slug: "api", RouteID: nkiRouteAPI, ContainerPort: 8000},
		})
		if got := r.Flatten()["NKI__TARGET"]; got != target {
			t.Errorf("NKI__TARGET = %q, want %q", got, target)
		}
	}
}
