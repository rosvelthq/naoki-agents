package main

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTerminalProxiesWebSocketToNkpod(t *testing.T) {
	// A process-wide proxy must never receive guest-control traffic.
	previous := websocket.DefaultDialer
	ambient := *previous
	ambient.Proxy = func(*http.Request) (*url.URL, error) {
		return nil, errors.New("unexpected ambient proxy")
	}
	websocket.DefaultDialer = &ambient
	t.Cleanup(func() { websocket.DefaultDialer = previous })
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
	conn, _, err := (&websocket.Dialer{HandshakeTimeout: time.Second}).Dial(url, nil)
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

func TestTerminalStreamsUnfinishedMessages(t *testing.T) {
	finish := make(chan struct{})
	defer close(finish)
	payload := bytes.Repeat([]byte("x"), 128<<10)
	pod := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		writer, err := conn.NextWriter(websocket.BinaryMessage)
		if err != nil {
			return
		}
		if _, err := writer.Write(payload); err != nil {
			return
		}
		// Keep the message open until the downstream has received its prefix.
		<-finish
		_ = writer.Close()
	}))
	defer pod.Close()
	host, rawPort, err := net.SplitHostPort(strings.TrimPrefix(pod.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(rawPort)
	node := &server{
		projects: map[string]*project{
			"project-1": {vms: map[string]*vm{"web": {name: "web", podIP: host}}},
		},
		terminalPodPort: port,
	}
	httpServer := httptest.NewServer(node.routes())
	defer httpServer.Close()
	conn, _, err := (&websocket.Dialer{HandshakeTimeout: time.Second}).Dial(
		"ws"+strings.TrimPrefix(httpServer.URL, "http")+"/v1/projects/project-1/environments/web/pty", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	kind, reader, err := conn.NextReader()
	if err != nil {
		t.Fatalf("unfinished message was buffered: %v", err)
	}
	// Leave room for both WebSocket writers' last, still-buffered frames.
	got := make([]byte, len(payload)/2)
	if _, err := io.ReadFull(reader, got); err != nil {
		t.Fatalf("message prefix not streamed: %v", err)
	}
	if kind != websocket.BinaryMessage || !bytes.Equal(got, payload[:len(got)]) {
		t.Fatal("message type or contents changed")
	}
}
