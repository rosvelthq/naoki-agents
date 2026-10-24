package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Control traffic is direct to the selected guest, never via an ambient proxy
// or a guest-selected redirect target.
var podControlClient = &http.Client{
	Transport: &http.Transport{
		DisableCompression:     true,
		DialContext:            (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConns:           100,
		MaxResponseHeaderBytes: 1 << 20,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("guest control redirects are not allowed")
	},
}

var podControlDialer = &websocket.Dialer{
	HandshakeTimeout: 45 * time.Second,
}

const (
	controlVsock           = "vsock"
	vsockSocketName        = "vsock.sock"
	jailVsockPath          = "/run/vsock.sock"
	guestCID               = 3
	maxVsockHandshakeBytes = 64
)

// controlSessions owns one VM's pending dials and open control connections.
// Teardown closes admission, cancels dials and drains connections before any
// address or socket path can be reused, for HTTP helpers as well as PTY.
type controlSessions struct {
	mu       sync.Mutex
	closed   bool
	sessions map[*controlSession]struct{}
	active   sync.WaitGroup
}

type controlSession struct {
	net.Conn
	owner  *controlSessions
	cancel context.CancelFunc
	once   sync.Once
}

func (s *controlSession) release() {
	s.once.Do(func() {
		s.owner.mu.Lock()
		delete(s.owner.sessions, s)
		s.owner.mu.Unlock()
		s.owner.active.Done()
	})
}

func (s *controlSession) Close() error {
	err := s.Conn.Close()
	s.release()
	return err
}

func (c *controlSessions) dial(ctx context.Context, network, address string, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &controlSession{owner: c, cancel: cancel}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("VM control sessions closed")
	}
	if c.sessions == nil {
		c.sessions = make(map[*controlSession]struct{})
	}
	c.sessions[s] = struct{}{}
	c.active.Add(1)
	c.mu.Unlock()

	conn, err := dial(ctx, network, address)
	c.mu.Lock()
	if err == nil && (c.closed || ctx.Err() != nil) {
		err = errors.New("VM control dial cancelled")
	}
	if err == nil {
		s.Conn, s.cancel = conn, nil
	}
	c.mu.Unlock()
	if err != nil {
		if conn != nil {
			conn.Close()
		}
		s.release()
		return nil, err
	}
	return s, nil
}

func (c *controlSessions) closeAndWait() {
	c.mu.Lock()
	c.closed = true
	stops := make([]func(), 0, len(c.sessions))
	for s := range c.sessions {
		if s.cancel != nil {
			stops = append(stops, s.cancel)
		} else {
			stops = append(stops, func() { s.Close() })
		}
	}
	c.mu.Unlock()
	for _, stop := range stops {
		stop()
	}
	c.active.Wait()
}

func vmVsockPath(vmDir string) string { return filepath.Join(vmDir, vsockSocketName) }

func vsockConfig(vmDir string) map[string]any {
	return map[string]any{"guest_cid": guestCID, "uds_path": vmVsockPath(vmDir)}
}

// Empty transport is the pre-vsock state format. Unknown values fail closed.
func (v *vm) dialControl(ctx context.Context, network, address string) (net.Conn, error) {
	switch v.controlTransport {
	case "", "tcp":
		return (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, address)
	case controlVsock:
		if v.vmDir == "" {
			return nil, errors.New("vsock VM directory missing")
		}
		return dialVsock(ctx, vmVsockPath(v.vmDir))
	default:
		return nil, fmt.Errorf("unknown pod control transport %q", v.controlTransport)
	}
}

func (v *vm) controlHost(port int) string {
	if v.controlTransport != "" && v.controlTransport != "tcp" {
		return fmt.Sprintf("nkpod:%d", nkpodPort)
	}
	return net.JoinHostPort(v.podIP, strconv.Itoa(port))
}

// Each operation owns its transport and closes idle connections on return.
// This keeps HTTP connection pools from crossing VM identities or lifetimes.
func (v *vm) controlClient() *http.Client {
	client := *podControlClient
	transport := podControlClient.Transport.(*http.Transport).Clone()
	transport.DisableCompression = true
	if v.controlTransport != "" && v.controlTransport != "tcp" {
		transport.DialContext = v.dialControl
	}
	dial := transport.DialContext
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return v.controlSessions.dial(ctx, network, address, dial)
	}
	client.Transport = transport
	return &client
}

func (v *vm) controlDialer() *websocket.Dialer {
	dialer := *podControlDialer
	dialer.NetDialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return v.controlSessions.dial(ctx, network, address, v.dialControl)
	}
	return &dialer
}

func dialVsock(ctx context.Context, path string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			conn.Close()
		}
	}()
	// Cancellation must interrupt the CONNECT exchange as well as the Unix dial.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(conn, "CONNECT %d\n", nkpodPort); err != nil {
		return nil, err
	}
	if err := readVsockHandshake(conn); err != nil {
		return nil, err
	}
	if !stop() {
		return nil, ctx.Err()
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, err
	}
	success = true
	return conn, nil
}

func readVsockHandshake(r io.Reader) error {
	// Read only through the newline: a buffered reader could swallow guest data.
	line := make([]byte, 0, maxVsockHandshakeBytes)
	var b [1]byte
	for len(line) < maxVsockHandshakeBytes {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return fmt.Errorf("vsock handshake: %w", err)
		}
		if b[0] == '\n' {
			s := string(line)
			if !strings.HasPrefix(s, "OK ") {
				return errors.New("vsock handshake: expected OK port")
			}
			port := strings.TrimPrefix(s, "OK ")
			if port == "" || strings.IndexFunc(port, func(c rune) bool { return c < '0' || c > '9' }) >= 0 {
				return errors.New("vsock handshake: invalid port")
			}
			// Firecracker returns its assigned host port, not the requested guest port.
			n, err := strconv.ParseUint(port, 10, 32)
			if err != nil || n == 0 {
				return errors.New("vsock handshake: invalid port")
			}
			return nil
		}
		line = append(line, b[0])
	}
	return errors.New("vsock handshake exceeds limit")
}

const maxPodResponseBytes = 16 << 20

func boundedCombinedOutput(cmd *exec.Cmd) ([]byte, error) {
	out := &tailBuffer{limit: 8 << 10}
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	return out.data, err
}

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("guest response exceeds %d bytes", limit)
	}
	return data, nil
}

// tailBuffer drains child output without retaining unbounded diagnostics.
// os/exec serializes writes when stdout and stderr share the same writer.
type tailBuffer struct {
	data  []byte
	limit int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if n >= b.limit {
		b.data = append(b.data[:0], p[n-b.limit:]...)
	} else {
		if excess := len(b.data) + n - b.limit; excess > 0 {
			copy(b.data, b.data[excess:])
			b.data = b.data[:len(b.data)-excess]
		}
		b.data = append(b.data, p...)
	}
	return n, nil
}
