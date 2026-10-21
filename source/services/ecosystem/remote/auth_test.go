package remote

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/services/ecosystem"
)

func TestBearerTokenOnEveryRequest(t *testing.T) {
	for _, token := range []string{"", "fake-client-token"} {
		t.Run(token, func(t *testing.T) {
			node := &fakeNode{t: t, provisionStatus: http.StatusAccepted, provisionBody: runningEcosystem(), execBody: ecosystem.WireExecResult{}}
			mux := node.mux()
			calls := make(chan string, 16)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				want := ""
				if token != "" {
					want = "Bearer " + token
				}
				got, present := r.Header["Authorization"]
				if r.Header.Get("Authorization") != want || (token == "" && present) {
					t.Errorf("%s %s auth=%q present=%v", r.Method, r.URL.Path, got, present)
				}
				calls <- r.Method + " " + r.URL.Path
				if strings.HasSuffix(r.URL.Path, "/pty") {
					conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
					if err == nil {
						_ = conn.Close()
					}
					return
				}
				mux.ServeHTTP(w, r)
			}))
			defer srv.Close()
			driver, err := New(srv.URL, WithBearerToken(token))
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			if _, err := driver.Provision(ctx, goodSpec()); err != nil {
				t.Fatal(err)
			}
			if _, err := driver.Inspect(ctx, "job-8f21"); err != nil {
				t.Fatal(err)
			}
			if _, err := driver.Exec(ctx, "job-8f21:agent", ecosystem.Command{Argv: []string{"true"}}); err != nil {
				t.Fatal(err)
			}
			if _, err := driver.RunTool(ctx, "job-8f21:agent", "test", []byte(`{}`)); err != nil {
				t.Fatal(err)
			}
			if err := driver.Renew(ctx, "job-8f21", time.Hour); err != nil {
				t.Fatal(err)
			}
			if err := driver.Destroy(ctx, "job-8f21"); err != nil {
				t.Fatal(err)
			}
			session, err := driver.Terminal(ctx, "job-8f21:agent", ecosystem.TerminalOptions{})
			if err != nil {
				t.Fatal(err)
			}
			_ = session.Close()
			if len(calls) != 7 {
				t.Fatalf("requests=%d want=7", len(calls))
			}
		})
	}
}

func TestUnauthorizedCodeSurvivesHTTPAndTerminal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"UNAUTHENTICATED","error":"bearer token required or invalid"}`))
	}))
	defer srv.Close()
	driver, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = driver.Inspect(context.Background(), "p")
	if !ecosystem.IsCode(err, ecosystem.CodeUnauthenticated) {
		t.Fatalf("inspect=%v", err)
	}
	_, err = driver.Terminal(context.Background(), "p:web", ecosystem.TerminalOptions{})
	if !ecosystem.IsCode(err, ecosystem.CodeUnauthenticated) {
		t.Fatalf("terminal=%v", err)
	}
}
