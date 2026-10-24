package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOwnersControlExecSurvivesVMReplacement(t *testing.T) {
	ownersSandbox(t)
	s := limitsServer()
	p := &project{jobID: "replace", subnetOctet: 1, vms: map[string]*vm{
		"api": {name: "api", podIP: "10.57.1.2"},
	}}
	s.projects[p.jobID] = p
	entered, release := make(chan struct{}), make(chan struct{})
	oldClient := podControlClient
	t.Cleanup(func() { podControlClient = oldClient })
	guestRequest := make(chan string, 1)
	podControlClient = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			close(entered)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-release:
			}
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				r, err := http.ReadRequest(bufio.NewReader(b))
				if err != nil {
					guestRequest <- ""
					return
				}
				body, _ := io.ReadAll(r.Body)
				r.Body.Close()
				guestRequest <- string(body)
				_, _ = fmt.Fprint(b, "HTTP/1.1 200 OK\r\nContent-Length: 14\r\nConnection: close\r\n\r\n{\"exitCode\":0}")
			}()
			return a, nil
		},
	}}
	r := httptest.NewRequest(http.MethodPost, "/exec", strings.NewReader(`{"command":["old-generation-command"]}`))
	r.SetPathValue("projectId", p.jobID)
	r.SetPathValue("name", "api")
	w := httptest.NewRecorder()
	done := make(chan error, 1)
	go func() { s.handleExec(w, r); done <- nil }()
	<-entered
	if err := s.destroyProject(context.Background(), p.jobID); err != nil {
		t.Fatal(err)
	}
	next, _, err := s.lockProjectForCreate(p.jobID)
	if err != nil {
		t.Fatal(err)
	}
	next.mu.Lock()
	next.vms["api"] = &vm{name: "api", podIP: "10.57.1.2"}
	next.mu.Unlock()
	next.opMu.Unlock()
	// The delayed dial now reaches the replacement at the recycled address.
	close(release)
	_ = ownersResult(t, done)
	select {
	case body := <-guestRequest:
		if body == "" {
			t.Fatal("fixture did not receive the HTTP request")
		}
		if strings.Contains(body, "old-generation-command") {
			t.Fatal("OWN-14: a command selected for the destroyed VM reached its replacement; delete never cancelled/drained the control operation")
		}
	default:
		t.Log("old control operation was cancelled before address reuse")
	}
}
