package wire

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func TestMicroVMNodeTokenReachesBothClientsWithoutBootstrapLogLeak(t *testing.T) {
	for _, token := range []string{"", "fake-bootstrap-node-token"} {
		t.Run(token, func(t *testing.T) {
			t.Setenv("INTERNAL__ENVIRONMENT__MICROVM__NODE_TOKEN", token)
			calls := make(chan string, 4)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls <- r.URL.Path
				want := ""
				if token != "" {
					want = "Bearer " + token
				}
				if r.Header.Get("Authorization") != want {
					t.Errorf("auth=%q want=%q", r.Header.Get("Authorization"), want)
				}
				if token == "" {
					if _, present := r.Header["Authorization"]; present {
						t.Error("empty token sent Authorization header")
					}
				}
				if strings.HasPrefix(r.URL.Path, "/v1/image-builds/") {
					_ = json.NewEncoder(w).Encode(map[string]string{"digest": "sha256:" + strings.Repeat("a", 64)})
				} else {
					_, _ = w.Write([]byte(`{"id":"p","status":"running"}`))
				}
			}))
			defer srv.Close()
			t.Setenv("INTERNAL__ENVIRONMENT__MICROVM__NODE_URL", srv.URL)
			cfg, err := config.Load()
			if err != nil {
				t.Fatal(err)
			}
			cfg.Environments.ProviderMode = "microvm"
			cfg.Environments.OCI = config.OCIConfig{ImageBuildImpl: "microvm", Registry: "127.0.0.1:11032"}

			// Bootstrap writes to stderr. Capture the real wiring log with a fake secret.
			file, err := os.CreateTemp(t.TempDir(), "bootstrap-log")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			previous := os.Stderr
			os.Stderr = file
			defer func() { os.Stderr = previous }()
			runtime, err := buildEcosystem(cfg.Environments, "", "localhost")
			if err != nil {
				t.Fatal(err)
			}
			builder, err := buildImageBuilder(t.Context(), cfg.Environments)
			if err != nil {
				t.Fatal(err)
			}
			os.Stderr = previous
			if _, err := runtime.Inspect(t.Context(), "p"); err != nil {
				t.Fatal(err)
			}
			if _, err := builder.Build(t.Context(), naokifile.Image{Base: "alpine:3.20"}, strings.Repeat("a", 64)); err != nil {
				t.Fatal(err)
			}
			if len(calls) != 2 {
				t.Fatalf("requests=%d", len(calls))
			}
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			logs, err := io.ReadAll(file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(logs), "bootstrap: image builder wired impl=microvm") {
				t.Fatalf("missing wiring log: %s", logs)
			}
			if strings.Contains(string(logs), "fake-bootstrap-node-token") {
				t.Fatal("bootstrap logged node token")
			}
		})
	}
}
