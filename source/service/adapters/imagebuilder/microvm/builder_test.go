package microvm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

func TestBuilder_BuildVerifyPublish(t *testing.T) {
	fp := strings.Repeat("a", 64)
	var sawBuild, sawVerify, sawPublish bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/build") && r.Method == http.MethodPost:
			sawBuild = true
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["base"] != "alpine:3.20" {
				t.Errorf("base=%v", body["base"])
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"digest": "sha256:" + strings.Repeat("b", 64)})
		case strings.HasSuffix(r.URL.Path, "/verify"):
			sawVerify = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case strings.HasSuffix(r.URL.Path, "/publish"):
			sawPublish = true
			_ = json.NewEncoder(w).Encode(map[string]string{
				"imageRef": "host.lima.internal:11032/naoki/naoki-build@sha256:" + strings.Repeat("c", 64),
				"digest":   "sha256:" + strings.Repeat("c", 64),
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	b, err := New(Config{
		NodeURL:          srv.URL,
		RegistryHost:     "127.0.0.1:11032",
		PushRegistryHost: "host.lima.internal:11032",
		AdvertisedHost:   "host.lima.internal:11032",
		PlainHTTP:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	img := naokifile.Image{
		Base:  "alpine:3.20",
		Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "echo hi"}},
	}
	d, err := b.Build(context.Background(), img, fp)
	if err != nil {
		t.Fatal(err)
	}
	if !sawBuild || !strings.HasPrefix(string(d), "sha256:") {
		t.Fatalf("build saw=%v digest=%s", sawBuild, d)
	}
	if err := b.Verify(context.Background(), d, naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}); err != nil {
		t.Fatal(err)
	}
	ref, err := b.Publish(context.Background(), d, fp, "alias")
	if err != nil {
		t.Fatal(err)
	}
	if !sawVerify || !sawPublish || !strings.Contains(ref, "host.lima.internal") {
		t.Fatalf("verify=%v publish=%v ref=%q", sawVerify, sawPublish, ref)
	}
}

func TestNew_RequiresNodeAndRegistry(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("expected error")
	}
}
