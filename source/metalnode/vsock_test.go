package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/services/ecosystem"
)

func TestVsockHandshake(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		ok          bool
	}{
		{"OK", "OK 1073741824\n", true},
		{"error", "ERR connection refused\n", false},
		{"garbage", "hello\n", false},
		{"missing port", "OK \n", false},
		{"negative", "OK -1\n", false},
		{"zero", "OK 0\n", false},
		{"overflow", "OK 4294967296\n", false},
		{"extra token", "OK 3 extra\n", false},
		{"missing newline", "OK 3", false},
		{"oversize", "OK " + strings.Repeat("1", maxVsockHandshakeBytes) + "\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := readVsockHandshake(strings.NewReader(tc.reply)); (err == nil) != tc.ok {
				t.Fatalf("err=%v want success=%v", err, tc.ok)
			}
		})
	}
}

func vsockTestDir(t *testing.T) string {
	t.Helper()
	// macOS test temp roots can exceed sockaddr_un's path limit.
	dir, err := os.MkdirTemp("/tmp", "nkv-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestDialVsock(t *testing.T) {
	for _, reply := range []string{"OK 123456\npayload", "ERR refused\n", "garbage\n", strings.Repeat("x", 100)} {
		t.Run(reply[:3], func(t *testing.T) {
			path := vmVsockPath(vsockTestDir(t))
			listener, err := net.Listen("unix", path)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					done <- err
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(2 * time.Second))
				line, err := bufio.NewReader(conn).ReadString('\n')
				if err == nil && line != "CONNECT 9090\n" {
					err = fmt.Errorf("command %q", line)
				}
				if err == nil {
					_, err = io.WriteString(conn, reply)
				}
				done <- err
			}()
			conn, err := dialVsock(context.Background(), path)
			if strings.HasPrefix(reply, "OK") {
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				raw, err := io.ReadAll(conn)
				if err != nil || string(raw) != "payload" {
					t.Fatalf("guest bytes lost: %q %v", raw, err)
				}
			} else if err == nil {
				conn.Close()
				t.Fatal("invalid handshake accepted")
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDialVsockCancellation(t *testing.T) {
	path := vmVsockPath(vsockTestDir(t))
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		conn, err := dialVsock(ctx, path)
		if conn != nil {
			conn.Close()
		}
		done <- err
	}()
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled handshake succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("handshake ignored cancellation")
	}
}

type fakeVsockListener struct{ net.Listener }

func (l fakeVsockListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err == nil && line != "CONNECT 9090\n" {
		err = fmt.Errorf("command %q", line)
	}
	if err == nil {
		_, err = io.WriteString(conn, "OK 123456\n")
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}

func serveFakeVsock(t *testing.T, dir string, handler http.Handler) {
	t.Helper()
	listener, err := net.Listen("unix", vmVsockPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: handler}
	go srv.Serve(fakeVsockListener{listener})
	t.Cleanup(func() { srv.Close() })
}

func TestVsockHTTPAndPTY(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:1")
	dir := vsockTestDir(t)
	serveFakeVsock(t, dir, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			io.WriteString(w, "ok")
		case "/exec":
			io.WriteString(w, `{"exitCode":0,"stdout":"vsock"}`)
		case "/tools/read_file":
			io.WriteString(w, `{"content":"vsock"}`)
		case "/pty":
			c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			kind, data, err := c.ReadMessage()
			if err == nil {
				c.WriteMessage(kind, data)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	v := &vm{controlTransport: controlVsock, vmDir: dir, podIP: "192.0.2.1"}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := waitNkpod(ctx, v); err != nil {
		t.Fatal(err)
	}
	out, err := podExec(ctx, v, ecosystem.WirePodExecRequest{Argv: []string{"true"}})
	if err != nil || out.Stdout != "vsock" {
		t.Fatalf("exec: %+v %v", out, err)
	}
	raw, status, err := podTool(ctx, v, "read_file", nil)
	if err != nil || status != 200 || string(raw) != `{"content":"vsock"}` {
		t.Fatalf("tool: %s %d %v", raw, status, err)
	}
	if err := mountEphemeralInPod(ctx, v, []ecosystem.WireMount{{Path: "/workspace"}}); err != nil {
		t.Fatal(err)
	}
	node := &server{projects: map[string]*project{"p": {vms: map[string]*vm{"web": v}}}}
	srv := httptest.NewServer(node.routes())
	defer srv.Close()
	c, _, err := (&websocket.Dialer{HandshakeTimeout: time.Second}).Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/projects/p/environments/web/pty", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if err := c.WriteMessage(websocket.BinaryMessage, []byte("pty-vsock")); err != nil {
		t.Fatal(err)
	}
	_, raw, err = c.ReadMessage()
	if err != nil || string(raw) != "pty-vsock" {
		t.Fatalf("pty: %q %v", raw, err)
	}
}

func TestVsockNeverFallsBackToTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	for _, transport := range []string{controlVsock, "unknown"} {
		v := &vm{controlTransport: transport, vmDir: vsockTestDir(t), podIP: "127.0.0.1"}
		c, err := v.dialControl(context.Background(), "tcp", listener.Addr().String())
		if err == nil {
			c.Close()
			t.Fatal("fell back to TCP")
		}
	}
	for _, transport := range []string{"", "tcp"} {
		v := &vm{controlTransport: transport}
		c, err := v.dialControl(context.Background(), "tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
}

func TestVsockAdoption(t *testing.T) {
	jailTestData(t)
	oldRead, oldLink := readCmdline, checkLinkExists
	t.Cleanup(func() { readCmdline, checkLinkExists = oldRead, oldLink })
	checkLinkExists = func(string) bool { return true }
	for _, tc := range []struct{ name, config, state, want string }{
		{"legacy", "", "", ""},
		{"new", controlVsock, controlVsock, controlVsock},
		{"missing state", controlVsock, "", controlVsock},
		{"state marker", "", controlVsock, controlVsock},
		{"old overlay", controlVsock, "tcp", controlVsock},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := vsockTestDir(t)
			cfgPath := filepath.Join(dir, "config.json")
			cfg := map[string]any{}
			if tc.config != "" {
				cfg["vsock"] = vsockConfig(dir)
			}
			if err := writeJSONFile(cfgPath, cfg); err != nil {
				t.Fatal(err)
			}
			transport, err := configControlTransport(cfgPath)
			if err != nil {
				t.Fatal(err)
			}
			readCmdline = func(int) (string, error) { return "firecracker --config-file " + cfgPath, nil }
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
			if tc.want == controlVsock {
				serveFakeVsock(t, dir, handler)
			} else {
				legacy := httptest.NewServer(handler)
				defer legacy.Close()
				directPodClientForTest(t, legacy.URL)
			}
			p := &project{jobID: "job", vms: map[string]*vm{"api": {controlTransport: tc.state, vmDir: dir, podIP: "127.0.0.1"}}}
			state := emptyDurableState()
			state.Projects["job"] = snapshotDurableProject(p)
			statePath := filepath.Join(dir, "state.json")
			if err := writeRuntimeState(statePath, state); err != nil {
				t.Fatal(err)
			}
			state, err = loadRuntimeState(statePath)
			if err != nil {
				t.Fatal(err)
			}
			live := []liveVM{{JobID: "job", Name: "api", VmDir: dir, ControlTransport: transport, PodIP: "127.0.0.1", Tap: "tap", FcPID: os.Getpid()}}
			merged := buildFromLiveWithOverlay(live, state)
			adopted, ok := adoptDurableVM(merged.Projects["job"].VMs["api"])
			if !ok || adopted.controlTransport != tc.want {
				t.Fatalf("adopted=%+v ok=%v", adopted, ok)
			}
			if err := waitNkpod(context.Background(), adopted); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVsockJailConfig(t *testing.T) {
	jailTestData(t)
	dir := filepath.Join(dataDir, "vms", "job", "api")
	for _, jailed := range []bool{false, true} {
		cfg := map[string]any{"boot-source": map[string]any{"kernel_image_path": filepath.Join(dataDir, "vmlinux")}, "drives": []any{}, "vsock": vsockConfig(dir)}
		want := vmVsockPath(dir)
		if jailed {
			want = jailVsockPath
			if err := translateJailConfig(cfg, dir); err != nil {
				t.Fatal(err)
			}
		}
		device := cfg["vsock"].(map[string]any)
		if device["uds_path"] != want || device["guest_cid"] != guestCID {
			t.Fatal(device)
		}
	}
}

func TestVsockResponseProtections(t *testing.T) {
	for _, mode := range []string{"redirect", "oversize"} {
		t.Run(mode, func(t *testing.T) {
			dir := vsockTestDir(t)
			serveFakeVsock(t, dir, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "redirect" {
					http.Redirect(w, r, "http://other.invalid/exec", http.StatusTemporaryRedirect)
					return
				}
				block := strings.Repeat("x", 64<<10)
				for n := 0; n <= maxPodResponseBytes; n += len(block) {
					if _, err := io.WriteString(w, block); err != nil {
						return
					}
				}
			}))
			v := &vm{controlTransport: controlVsock, vmDir: dir}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, _, err := podTool(ctx, v, "read_file", nil)
			want := "exceeds"
			if mode == "redirect" {
				want = "redirects are not allowed"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("%s: %v", mode, err)
			}
			client := v.controlClient()
			defer client.CloseIdleConnections()
			transport := client.Transport.(*http.Transport)
			if transport.Proxy != nil || transport.MaxResponseHeaderBytes != 1<<20 || v.controlDialer().Proxy != nil {
				t.Fatal("control protections lost")
			}
		})
	}
}

func TestVsockSeparateVMIdentity(t *testing.T) {
	var guests []*vm
	for _, name := range []string{"first", "second"} {
		dir := vsockTestDir(t)
		serveFakeVsock(t, dir, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"stdout":%q}`, name) }))
		guests = append(guests, &vm{controlTransport: controlVsock, vmDir: dir, podIP: "192.0.2.1"})
	}
	for i, v := range guests {
		out, err := podExec(context.Background(), v, ecosystem.WirePodExecRequest{})
		if err != nil || out.Stdout != []string{"first", "second"}[i] {
			t.Fatalf("wrong VM: %+v %v", out, err)
		}
	}
}
