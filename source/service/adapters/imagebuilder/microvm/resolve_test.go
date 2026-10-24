package microvm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

type resolveTransport func(*http.Request) (*http.Response, error)

func (f resolveTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestResolveManifestHEAD(t *testing.T) {
	fingerprint := "sha256:" + strings.Repeat("a", 64)
	digest := "sha256:" + strings.Repeat("b", 64)
	transportErr := errors.New("connection refused")
	for _, tc := range []struct {
		name    string
		status  int
		digest  string
		body    string
		err     error
		found   bool
		wantErr bool
	}{
		{name: "current tag digest", status: 200, digest: digest, found: true},
		{name: "missing", status: 404},
		{name: "manifest unknown", status: 400, body: `{"errors":[{"code":"MANIFEST_UNKNOWN"}]}`},
		{name: "unauthorized", status: 401, wantErr: true},
		{name: "forbidden", status: 403, wantErr: true},
		{name: "server failure", status: 503, wantErr: true},
		{name: "missing digest header", status: 200, wantErr: true},
		{name: "transport failure", err: transportErr, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = original })
			calls := 0
			http.DefaultTransport = resolveTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodHead || !strings.HasSuffix(r.URL.Path, "/manifests/naoki-"+strings.Repeat("a", 64)) || r.Header.Get("Accept") != manifestAccept {
					t.Fatalf("unexpected manifest request: %s %s %v", r.Method, r.URL, r.Header)
				}
				if tc.err != nil {
					return nil, tc.err
				}
				header := make(http.Header)
				header.Set("Docker-Content-Digest", tc.digest)
				return &http.Response{StatusCode: tc.status, Status: http.StatusText(tc.status), Header: header, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			builder, err := New(Config{NodeURL: "http://node.invalid", RegistryHost: "registry.invalid", PlainHTTP: true})
			if err != nil {
				t.Fatal(err)
			}
			ref, found, err := builder.Resolve(context.Background(), fingerprint)
			if found != tc.found || (err != nil) != tc.wantErr || calls != 1 {
				t.Fatalf("ref=%q found=%v err=%v calls=%d", ref, found, err, calls)
			}
			if found && ref != "registry.invalid/naoki/naoki-build@"+digest {
				t.Fatalf("ref=%q", ref)
			}
			if tc.wantErr && !errors.Is(err, output.ErrInfrastructure) {
				t.Fatalf("missing infrastructure classification: %v", err)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatalf("lost transport error: %v", err)
			}
		})
	}
}
