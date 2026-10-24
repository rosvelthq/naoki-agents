package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBootReadinessDeliversEnvironment(t *testing.T) {
	for _, scenario := range []string{"env", "empty", "old guest", "failure", "not ready"} {
		t.Run(scenario, func(t *testing.T) {
			var calls []string
			env := map[string]string{"SECRET": "boot value", "MULTILINE": "first\nsecond"}
			if scenario == "empty" {
				env = nil
			}
			fakeBootControl(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, r.Method+" "+r.URL.Path)
				if r.URL.Path == "/healthz" {
					if scenario == "not ready" {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					w.WriteHeader(http.StatusOK)
					return
				}
				if r.Method != http.MethodPut || r.URL.Path != "/boot-env" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				var got map[string]string
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Error(err)
				}
				if env == nil {
					if string(raw) != "{}" {
						t.Errorf("empty env=%s", raw)
					}
				} else if !reflect.DeepEqual(got, env) {
					t.Errorf("env=%v", got)
				}
				switch scenario {
				case "old guest":
					http.Error(w, "secret response", http.StatusNotFound)
				case "failure":
					http.Error(w, "secret response", http.StatusInternalServerError)
				default:
					w.WriteHeader(http.StatusNoContent)
				}
			}))
			timeout := 2 * time.Second
			if scenario == "not ready" {
				timeout = 20 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			err := waitNkpodWithBootEnv(ctx, &vm{podIP: "192.0.2.1"}, env)
			if scenario == "old guest" {
				if err == nil || !strings.Contains(err.Error(), "disk-helper image/pin mismatch") {
					t.Fatalf("missing upgrade diagnostic: %v", err)
				}
			} else if scenario == "failure" || scenario == "not ready" {
				if err == nil {
					t.Fatal("boot accepted failed PUT")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if err != nil && strings.Contains(err.Error(), "secret response") {
				t.Fatal("guest response leaked")
			}
			want := []string{"GET /healthz", "PUT /boot-env"}
			if scenario == "not ready" {
				want = want[:1]
			}
			if !reflect.DeepEqual(calls, want) {
				t.Fatalf("calls=%v", calls)
			}
		})
	}
}

func TestPrepareRootfsNeverWritesBootEnvironment(t *testing.T) {
	for _, helper := range []bool{false, true} {
		t.Run(map[bool]string{false: "host", true: "helper"}[helper], func(t *testing.T) {
			dir := t.TempDir()
			disk := filepath.Join(dir, "rootfs.ext4")
			contents := strings.Repeat("d", 4096)
			writeTestFile(t, disk, contents, 0o600)
			bin := filepath.Join(dir, "bin")
			trace := filepath.Join(dir, "host-mount")
			writeTestFile(t, filepath.Join(bin, "mount"), "#!/bin/sh\ntouch "+shellQuote(trace)+"\nexit 1\n", 0o755)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("NAOKI_DISK_HELPER", map[bool]string{false: "", true: "1"}[helper])
			old := prepareRootfsHelper
			t.Cleanup(func() { prepareRootfsHelper = old })
			calls := 0
			prepareRootfsHelper = func(_ context.Context, req diskRequest, inputs []diskInput, output string) (map[string]int64, error) {
				calls++
				if req.Operation != "prepare" || len(req.Env) != 0 || len(inputs) != 1 {
					t.Fatalf("unexpected disk request: %+v", req)
				}
				raw, err := json.Marshal(req)
				if err != nil || strings.Contains(string(raw), `"env"`) {
					t.Fatal("disk request contains env")
				}
				writeTestFile(t, filepath.Join(output, "rootfs.ext4"), contents, 0o600)
				return map[string]int64{"rootfs.ext4": 4096}, nil
			}
			if err := prepareRootfs(context.Background(), disk, 0); err != nil {
				t.Fatal(err)
			}
			if helper && calls != 1 || !helper && calls != 0 {
				t.Fatalf("helper calls=%d", calls)
			}
			got, err := os.ReadFile(disk)
			if err != nil || string(got) != contents {
				t.Fatal("disk changed")
			}
			if _, err := os.Stat(trace); !os.IsNotExist(err) {
				t.Fatal("boot mounted disk to inject environment")
			}
		})
	}
}

func TestBuildStepSourcesTmpfsEnvironment(t *testing.T) {
	step := restoredBuildStep("printf done")
	if !strings.Contains(step, ". /run/naoki/runtime.env") || strings.Contains(step, "/usr/local/lib/naoki/runtime.env") || !strings.HasSuffix(step, "\nprintf done") {
		t.Fatalf("build prefix: %s", step)
	}
}

// Exercise the real HTTP client/readiness path without requiring permission to
// bind sockets. Vsock framing itself is covered by vsock_test.go.
func fakeBootControl(t *testing.T, handler http.Handler) {
	t.Helper()
	old := podControlClient
	t.Cleanup(func() { podControlClient = old })
	client := *old
	client.Transport = &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		host, guest := net.Pipe()
		go func() {
			defer guest.Close()
			req, err := http.ReadRequest(bufio.NewReader(guest))
			if err != nil {
				// The client hangs up when its readiness deadline passes, possibly
				// after the test returned; reporting then panics the whole run.
				return
			}
			defer req.Body.Close()
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)
			response := recorder.Result()
			defer response.Body.Close()
			_ = response.Write(guest)
		}()
		return host, nil
	}}
	podControlClient = &client
}
