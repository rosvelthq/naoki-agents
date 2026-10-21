package remote

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/services/ecosystem"
)

// Terminal opens the unit's nkpod PTY through nknode's WebSocket proxy.
func (r *Driver) Terminal(ctx context.Context, ref ecosystem.UnitRef, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error) {
	const op = "Terminal"
	if err := r.decl.Require(ecosystem.CapTerminal, op); err != nil {
		return nil, err
	}
	id, name, err := splitUnitRef(op, ref)
	if err != nil {
		return nil, err
	}
	endpoint, err := url.Parse(r.unitURL(id, name) + "/pty")
	if err != nil {
		return nil, ecosystem.Wrap(ecosystem.CodeInternal, op, err)
	}
	if endpoint.Scheme == "https" {
		endpoint.Scheme = "wss"
	} else {
		endpoint.Scheme = "ws"
	}
	query := endpoint.Query()
	if opts.Columns > 0 {
		query.Set("cols", strconv.Itoa(int(opts.Columns)))
	}
	if opts.Rows > 0 {
		query.Set("rows", strconv.Itoa(int(opts.Rows)))
	}
	if opts.WorkDir != "" {
		query.Set("cwd", opts.WorkDir)
	}
	endpoint.RawQuery = query.Encode()
	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, endpoint.String(), r.authHeaders())
	if err != nil {
		if resp != nil {
			defer resp.Body.Close()
			code := ecosystem.CodeUnavailable
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				code = ecosystem.CodeUnauthenticated
			case http.StatusBadRequest:
				code = ecosystem.CodeInvalid
			case http.StatusNotFound:
				code = ecosystem.CodeNotFound
			case http.StatusNotImplemented:
				code = ecosystem.CodeUnsupported
			}
			return nil, ecosystem.Errorf(code, op, "nknode terminal: %s", resp.Status)
		}
		return nil, ecosystem.Wrap(ecosystem.CodeUnavailable, op, err)
	}
	return &websocketTerminal{conn: conn}, nil
}

type websocketTerminal struct {
	conn *websocket.Conn
	read io.Reader
	mu   sync.Mutex
}

func (s *websocketTerminal) Read(p []byte) (int, error) {
	for {
		if s.read != nil {
			n, err := s.read.Read(p)
			if !errors.Is(err, io.EOF) {
				return n, err
			}
			s.read = nil
			if n > 0 {
				return n, nil
			}
		}
		messageType, reader, err := s.conn.NextReader()
		if err != nil {
			return 0, err
		}
		if messageType != websocket.BinaryMessage {
			_, _ = io.Copy(io.Discard, reader)
			continue
		}
		s.read = reader
	}
}

func (s *websocketTerminal) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.conn.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *websocketTerminal) Resize(ctx context.Context, columns, rows uint16) error {
	payload, err := json.Marshal(struct {
		Type    string `json:"type"`
		Columns uint16 `json:"cols"`
		Rows    uint16 `json:"rows"`
	}{Type: "resize", Columns: columns, Rows: rows})
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if deadline, ok := ctx.Deadline(); ok {
		_ = s.conn.SetWriteDeadline(deadline)
		defer func() { _ = s.conn.SetWriteDeadline(time.Time{}) }()
	}
	return s.conn.WriteMessage(websocket.TextMessage, payload)
}

func (s *websocketTerminal) Close() error { return s.conn.Close() }
