//go:build !windows

package main

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestResolveUnixShell(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		passwd   string
		execMode os.FileMode
		paths    map[string]string
		want     detectedShell
		wantErr  bool
	}{
		{name: "NAOKI_SHELL path wins", env: map[string]string{"NAOKI_SHELL": "/custom/fish", "SHELL": "/bin/zsh"}, passwd: "root:x:0:0:root:/root:/bin/bash\n", execMode: 0o755, want: detectedShell{Path: "/custom/fish", Why: "set by NAOKI_SHELL"}},
		{name: "NAOKI_SHELL name wins", env: map[string]string{"NAOKI_SHELL": "nu"}, paths: map[string]string{"nu": "/bin/nu"}, want: detectedShell{Path: "/bin/nu", Why: "set by NAOKI_SHELL"}},
		{name: "unknown NAOKI_SHELL rejected", env: map[string]string{"NAOKI_SHELL": "/usr/bin/python"}, execMode: 0o755, wantErr: true},
		{name: "missing NAOKI_SHELL rejected", env: map[string]string{"NAOKI_SHELL": "fish"}, wantErr: true},
		{name: "root login shell", passwd: "root:x:0:0:root:/root:/custom/zsh\n", execMode: 0o755, want: detectedShell{Path: "/custom/zsh", Why: "root login shell from /etc/passwd"}},
		{name: "unknown root shell uses SHELL", env: map[string]string{"SHELL": "/custom/fish"}, passwd: "root:x:0:0:root:/root:/usr/bin/python\n", execMode: 0o755, want: detectedShell{Path: "/custom/fish", Why: "set by $SHELL"}},
		{name: "non executable root uses SHELL name", env: map[string]string{"SHELL": "dash"}, passwd: "root:x:0:0:root:/root:/custom/zsh\n", execMode: 0o644, paths: map[string]string{"dash": "/bin/dash"}, want: detectedShell{Path: "/bin/dash", Why: "set by $SHELL"}},
		{name: "unknown SHELL falls back to bash", env: map[string]string{"SHELL": "/usr/bin/python"}, paths: map[string]string{"bash": "/bin/bash"}, want: detectedShell{Path: "/bin/bash", Why: "bash fallback"}},
		{name: "missing passwd falls back to sh", paths: map[string]string{"sh": "/bin/sh"}, want: detectedShell{Path: "/bin/sh", Why: "sh fallback"}},
		{name: "nothing available", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			getenv := func(key string) string { return test.env[key] }
			readFile := func(string) ([]byte, error) {
				if test.passwd == "" {
					return nil, os.ErrNotExist
				}
				return []byte(test.passwd), nil
			}
			stat := func(string) (os.FileInfo, error) {
				if test.execMode == 0 {
					return nil, os.ErrNotExist
				}
				return fakeFileInfo{mode: test.execMode}, nil
			}
			lookPath := func(name string) (string, error) {
				if path := test.paths[name]; path != "" {
					return path, nil
				}
				return "", errors.New("not found")
			}
			got, err := resolveUnixShell(getenv, readFile, stat, lookPath)
			if test.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("resolveUnixShell() = %+v, %v; want %+v", got, err, test.want)
			}
		})
	}
}

func TestShellBaseAndInteractiveArgs(t *testing.T) {
	for input, want := range map[string]string{
		`C:\Program Files\PowerShell\7\PWSH.EXE`: "pwsh",
		"/usr/bin/ZSH":                           "zsh",
		"bash":                                   "bash",
	} {
		if got := shellBase(input); got != want {
			t.Errorf("shellBase(%q) = %q, want %q", input, got, want)
		}
	}
	if got := interactiveShellArgs("pwsh.exe"); len(got) != 1 || got[0] != "-NoLogo" {
		t.Fatalf("pwsh args = %#v", got)
	}
	if got := interactiveShellArgs("/bin/bash"); len(got) != 0 {
		t.Fatalf("bash args = %#v", got)
	}
}

func TestParseTerminalControl(t *testing.T) {
	control, err := parseTerminalControl([]byte(`{"type":"resize","cols":132,"rows":43}`))
	if err != nil || control.Columns != 132 || control.Rows != 43 {
		t.Fatalf("parseTerminalControl() = %+v, %v", control, err)
	}
	for _, raw := range []string{`{}`, `{"type":"other","cols":80,"rows":24}`, `{"type":"resize","cols":0,"rows":24}`, `{`} {
		if _, err := parseTerminalControl([]byte(raw)); err == nil {
			t.Errorf("parseTerminalControl(%q) unexpectedly succeeded", raw)
		}
	}
}

func TestPTYWebSocketRunsNativeShell(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(handlePTY))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/pty?cwd=" + url.QueryEscape(t.TempDir())
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial /pty: %v", err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("echo hi\nexit\n")); err != nil {
		t.Fatalf("write shell: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var output strings.Builder
	for !strings.Contains(output.String(), "hi") {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read shell: %v; output=%q", err, output.String())
		}
		if messageType == websocket.BinaryMessage {
			output.Write(payload)
		}
	}
}

type fakeFileInfo struct{ mode os.FileMode }

func (fakeFileInfo) Name() string        { return "shell" }
func (fakeFileInfo) Size() int64         { return 0 }
func (f fakeFileInfo) Mode() os.FileMode { return f.mode }
func (fakeFileInfo) ModTime() time.Time  { return time.Time{} }
func (fakeFileInfo) IsDir() bool         { return false }
func (fakeFileInfo) Sys() any            { return nil }

func TestPTYUsesBootEnvWithRequestOverrides(t *testing.T) {
	store := testBootEnvStore(t)
	w := putTestBootEnv(t, store, map[string]string{"VALUE": "boot", "BOOT_ONLY": "retained", "TERM": "boot-term"})
	if w.Code != http.StatusNoContent {
		t.Fatal(w.Body.String())
	}
	server := httptest.NewServer(http.HandlerFunc(handlePTY))
	defer server.Close()
	header := http.Header{}
	header.Set(terminalEnvironmentHeader, base64.RawURLEncoding.EncodeToString([]byte(`{"VALUE":"request","TERM":"vt100","NAOKI_SHELL":"/bin/sh"}`)))
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/pty?cwd=" + url.QueryEscape(t.TempDir())
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte(`printf 'boot-env:%s:%s:%s\n' "$VALUE" "$BOOT_ONLY" "$TERM"`+"\n")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var output strings.Builder
	for !strings.Contains(output.String(), "boot-env:request:retained:vt100") {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read: %v output=%q", err, output.String())
		}
		output.Write(payload)
	}
}
