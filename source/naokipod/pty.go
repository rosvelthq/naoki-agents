package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
)

const terminalEnvironmentHeader = "X-Naoki-Environment"

type terminalPTY interface {
	io.ReadWriteCloser
	Resize(columns, rows uint16) error
}

type terminalControl struct {
	Type    string `json:"type"`
	Columns uint16 `json:"cols"`
	Rows    uint16 `json:"rows"`
}

func handlePTY(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !websocket.IsWebSocketUpgrade(r) {
		http.Error(w, "websocket upgrade required", http.StatusBadRequest)
		return
	}
	columns, err := terminalDimension(r.URL.Query().Get("cols"), 80)
	if err != nil {
		http.Error(w, "invalid cols", http.StatusBadRequest)
		return
	}
	rows, err := terminalDimension(r.URL.Query().Get("rows"), 24)
	if err != nil {
		http.Error(w, "invalid rows", http.StatusBadRequest)
		return
	}
	cwd := strings.TrimSpace(r.URL.Query().Get("cwd"))
	if cwd == "" {
		cwd = defaultTerminalWorkDir()
	}
	env, err := bootCommandEnviron(terminalEnvironment(r.Header.Get(terminalEnvironmentHeader)))
	if err != nil {
		http.Error(w, "cannot read boot environment", http.StatusInternalServerError)
		return
	}
	if !environHasKey(env, "TERM") {
		env = mergeEnviron(env, map[string]string{"TERM": "xterm-256color"})
	}
	shell, err := resolveNativeShell(environLookup(env))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	session, err := startNativePTY(shell, cwd, env, columns, rows)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer session.Close()
	log.Printf("terminal opened shell=%q why=%q", shell.Path, shell.Why)

	conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(1 << 20)

	done := make(chan error, 2)
	go terminalOutput(conn, session, done)
	go terminalInput(conn, session, done)
	<-done
}

func environLookup(env []string) func(string) string {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	return func(key string) string { return values[key] }
}

func terminalOutput(conn *websocket.Conn, session terminalPTY, done chan<- error) {
	buffer := make([]byte, 32*1024)
	for {
		n, err := session.Read(buffer)
		if n > 0 {
			if writeErr := conn.WriteMessage(websocket.BinaryMessage, buffer[:n]); writeErr != nil {
				done <- writeErr
				return
			}
		}
		if err != nil {
			done <- err
			return
		}
	}
}

func terminalInput(conn *websocket.Conn, session terminalPTY, done chan<- error) {
	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			done <- err
			return
		}
		switch messageType {
		case websocket.BinaryMessage:
			if _, err := session.Write(payload); err != nil {
				done <- err
				return
			}
		case websocket.TextMessage:
			control, err := parseTerminalControl(payload)
			if err != nil {
				continue
			}
			if err := session.Resize(control.Columns, control.Rows); err != nil {
				done <- err
				return
			}
		}
	}
}

func parseTerminalControl(payload []byte) (terminalControl, error) {
	var control terminalControl
	if err := json.Unmarshal(payload, &control); err != nil {
		return terminalControl{}, err
	}
	if control.Type != "resize" || control.Columns == 0 || control.Rows == 0 {
		return terminalControl{}, errors.New("invalid terminal control message")
	}
	return control, nil
}

func terminalDimension(raw string, fallback uint16) (uint16, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || value == 0 {
		return 0, fmt.Errorf("invalid terminal dimension")
	}
	return uint16(value), nil
}

func terminalEnvironment(encoded string) map[string]string {
	if encoded == "" {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	var env map[string]string
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil
	}
	return env
}
