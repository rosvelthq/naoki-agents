package remote

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/services/ecosystem"
)

func TestTerminalStreamsBinaryAndResize(t *testing.T) {
	resize := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/projects/project-1/environments/web/pty" || r.URL.Query().Get("cols") != "100" || r.URL.Query().Get("rows") != "30" {
			http.Error(w, "bad terminal request", http.StatusBadRequest)
			return
		}
		conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			messageType, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if messageType == websocket.TextMessage {
				resize <- string(payload)
				continue
			}
			_ = conn.WriteMessage(messageType, payload)
		}
	}))
	defer server.Close()

	driver, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	session, err := driver.Terminal(context.Background(), "project-1:web", ecosystem.TerminalOptions{Columns: 100, Rows: 30})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 5)
	if _, err := session.Read(buffer); err != nil || string(buffer) != "hello" {
		t.Fatalf("Read() = %q, %v", buffer, err)
	}
	if err := session.Resize(context.Background(), 120, 40); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-resize:
		if got != `{"type":"resize","cols":120,"rows":40}` {
			t.Fatalf("resize = %s", got)
		}
	case <-time.After(time.Second):
		t.Fatal("resize was not forwarded")
	}
}
