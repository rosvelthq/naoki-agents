package microvm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

// stubNode is a node plus the registry it pushes to, on one listener: the
// builder talks to both, and a test that cannot tell them apart would silently
// reach whatever really listens on the configured registry port.
type stubNode struct {
	srv *httptest.Server

	publishDigest string // digest the node reports in imageRef after the push
	servedDigest  string // digest the registry answers for the fingerprint tag; "" = 404

	sawBuild, sawVerify, sawPublish bool
}

func newStubNode(t *testing.T, publishDigest, servedDigest string) *stubNode {
	t.Helper()
	s := &stubNode{publishDigest: publishDigest, servedDigest: servedDigest}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/build") && r.Method == http.MethodPost:
			s.sawBuild = true
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["base"] != "alpine:3.20" {
				t.Errorf("base=%v", body["base"])
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"digest": "sha256:" + strings.Repeat("b", 64)})
		case strings.HasSuffix(r.URL.Path, "/verify"):
			s.sawVerify = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case strings.HasSuffix(r.URL.Path, "/publish"):
			s.sawPublish = true
			_ = json.NewEncoder(w).Encode(map[string]string{
				"imageRef": s.host() + "/naoki/naoki-build@" + s.publishDigest,
				"digest":   s.publishDigest,
			})
		case strings.Contains(r.URL.Path, "/v2/") && strings.Contains(r.URL.Path, "/manifests/"):
			if s.servedDigest == "" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Docker-Content-Digest", s.servedDigest)
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *stubNode) host() string {
	u, _ := url.Parse(s.srv.URL)
	return u.Host
}

func (s *stubNode) builder(t *testing.T) *Builder {
	t.Helper()
	b, err := New(Config{
		NodeURL:          s.srv.URL,
		RegistryHost:     s.host(),
		PushRegistryHost: s.host(),
		AdvertisedHost:   s.host(),
		PlainHTTP:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func buildAndPublish(t *testing.T, b *Builder, fp string) (string, error) {
	t.Helper()
	img := naokifile.Image{
		Base:  "alpine:3.20",
		Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "echo hi"}},
	}
	d, err := b.Build(context.Background(), img, fp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(d), "sha256:") {
		t.Fatalf("build digest=%s", d)
	}
	if err := b.Verify(context.Background(), d, naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}); err != nil {
		t.Fatal(err)
	}
	return b.Publish(context.Background(), d, fp, "alias")
}

func TestBuilder_BuildVerifyPublish(t *testing.T) {
	fp := strings.Repeat("a", 64)
	pushed := "sha256:" + strings.Repeat("c", 64)
	s := newStubNode(t, pushed, pushed)

	ref, err := buildAndPublish(t, s.builder(t), fp)
	if err != nil {
		t.Fatal(err)
	}
	if !s.sawBuild || !s.sawVerify || !s.sawPublish {
		t.Fatalf("build=%v verify=%v publish=%v", s.sawBuild, s.sawVerify, s.sawPublish)
	}
	if !strings.Contains(ref, s.host()) {
		t.Fatalf("ref=%q", ref)
	}
}

// A daemon backed by the containerd image store reports an Image.Id that IS the
// manifest digest, so the pushed digest equals the one Build returned. That is
// a correct push, and the guard used to refuse it.
func TestPublish_AcceptsDigestEqualToBuildLocalID(t *testing.T) {
	fp := strings.Repeat("a", 64)
	same := "sha256:" + strings.Repeat("b", 64) // == what /build returned
	s := newStubNode(t, same, same)

	ref, err := buildAndPublish(t, s.builder(t), fp)
	if err != nil {
		t.Fatalf("publish refused a digest the registry serves: %v", err)
	}
	if !strings.Contains(ref, same) {
		t.Fatalf("ref=%q, want the pushed digest", ref)
	}
}

func TestPublish_RejectsWhenRegistryDoesNotServeTheDigest(t *testing.T) {
	fp := strings.Repeat("a", 64)

	t.Run("tag missing", func(t *testing.T) {
		s := newStubNode(t, "sha256:"+strings.Repeat("c", 64), "")
		if _, err := buildAndPublish(t, s.builder(t), fp); err == nil {
			t.Fatal("expected refusal when the registry has no such tag")
		}
	})

	t.Run("digest mismatch", func(t *testing.T) {
		s := newStubNode(t, "sha256:"+strings.Repeat("c", 64), "sha256:"+strings.Repeat("d", 64))
		if _, err := buildAndPublish(t, s.builder(t), fp); err == nil {
			t.Fatal("expected refusal when the registry serves another manifest")
		}
	})

	t.Run("no digest in ref", func(t *testing.T) {
		s := newStubNode(t, "", "sha256:"+strings.Repeat("c", 64))
		if _, err := buildAndPublish(t, s.builder(t), fp); err == nil {
			t.Fatal("expected refusal when the node returns a ref with no digest")
		}
	})
}

func TestNew_RequiresNodeAndRegistry(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestBuilder_NodeBearerTokenOnlySentToNode(t *testing.T) {
	for _, token := range []string{"", "fake-builder-token"} {
		t.Run(token, func(t *testing.T) {
			pushed := "sha256:" + strings.Repeat("c", 64)
			node := newStubNode(t, pushed, pushed)
			delegate := node.srv.Config.Handler
			calls := make(chan string, 8)
			node.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				want := ""
				if strings.HasPrefix(r.URL.Path, "/v1/") {
					calls <- r.URL.Path
					if token != "" {
						want = "Bearer " + token
					}
				}
				if r.Header.Get("Authorization") != want {
					t.Errorf("%s: auth=%q want=%q", r.URL.Path, r.Header.Get("Authorization"), want)
				}
				if want == "" {
					if _, ok := r.Header["Authorization"]; ok {
						t.Errorf("%s: unexpected Authorization header", r.URL.Path)
					}
				}
				delegate.ServeHTTP(w, r)
			})
			builder := node.builder(t)
			builder.cfg.NodeToken = token
			if _, err := buildAndPublish(t, builder, strings.Repeat("a", 64)); err != nil {
				t.Fatal(err)
			}
			if len(calls) != 3 {
				t.Fatalf("node requests=%d want=3", len(calls))
			}
		})
	}
}
