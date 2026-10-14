package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestTerminalProxiesWebSocketToNkpod(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	podServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pty" || r.URL.Query().Get("cols") != "100" {
			http.Error(w, "bad upstream request", http.StatusBadRequest)
			return
		}
		conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		messageType, payload, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(messageType, payload)
		}
	})}
	go podServer.Serve(listener)
	defer podServer.Close()
	_, rawPort, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(rawPort)

	node := &server{
		projects: map[string]*project{
			"project-1": {vms: map[string]*vm{"web": {name: "web", podIP: "127.0.0.1"}}},
		},
		terminalPodPort: port,
	}
	server := httptest.NewServer(node.routes())
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/projects/project-1/environments/web/pty?cols=100&rows=30"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial node terminal: %v", err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	messageType, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if messageType != websocket.BinaryMessage || string(payload) != "hello" {
		t.Fatalf("proxied message = type %d %q", messageType, payload)
	}
}
