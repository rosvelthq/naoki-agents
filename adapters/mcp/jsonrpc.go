package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
)

// jsonrpc2 implements JSON-RPC 2.0 over a stream using newline-delimited JSON
// (one JSON object per line). This matches mcp-remote, Cursor, and the common MCP stdio convention.
// json.Encoder.Encode already appends a newline, so writes are one message per line.
type jsonrpc2 struct {
	conn      io.ReadWriteCloser
	enc       *json.Encoder
	r         *bufio.Reader
	reqID     int
	reqMu     sync.Mutex
	pending   map[int]chan *json.RawMessage
	pendingMu sync.RWMutex
	readErr   error
	readOnce  sync.Once
}

func newJSONRPC2(conn io.ReadWriteCloser) *jsonrpc2 {
	return &jsonrpc2{
		conn:    conn,
		enc:     json.NewEncoder(conn), // Encoder.Encode() adds \n per message
		r:       bufio.NewReader(conn),
		pending: make(map[int]chan *json.RawMessage),
	}
}

func (j *jsonrpc2) readMessage() ([]byte, error) {
	// Newline-delimited: one JSON-RPC message per line
	line, err := j.r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	line = strings.TrimSuffix(line, "\n")
	if line == "" {
		return nil, io.EOF
	}
	return []byte(line), nil
}

type rpcMessage struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *int             `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  *json.RawMessage `json:"params,omitempty"`
	Result  *json.RawMessage `json:"result,omitempty"`
	Error   *rpcError        `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (j *jsonrpc2) nextID() int {
	j.reqMu.Lock()
	defer j.reqMu.Unlock()
	j.reqID++
	return j.reqID
}

// Call sends a request and blocks until the response arrives.
func (j *jsonrpc2) Call(method string, params interface{}) (result *json.RawMessage, err error) {
	id := j.nextID()
	ch := make(chan *json.RawMessage, 1)
	j.pendingMu.Lock()
	j.pending[id] = ch
	j.pendingMu.Unlock()
	defer func() {
		j.pendingMu.Lock()
		delete(j.pending, id)
		j.pendingMu.Unlock()
	}()

	req := rpcMessage{JSONRPC: "2.0", ID: &id, Method: method, Params: rawJSON(params)}
	if err := j.enc.Encode(req); err != nil {
		return nil, err
	}

	j.readOnce.Do(func() { go j.readLoop() })

	raw := <-ch
	if raw == nil && j.readErr != nil {
		return nil, j.readErr
	}
	if raw != nil {
		var e rpcError
		if json.Unmarshal(*raw, &e) == nil && e.Message != "" {
			return nil, fmt.Errorf("MCP error %d: %s", e.Code, e.Message)
		}
	}
	return raw, nil
}

// Notify sends a notification (no response expected).
func (j *jsonrpc2) Notify(method string, params interface{}) error {
	req := rpcMessage{JSONRPC: "2.0", Method: method, Params: rawJSON(params)}
	return j.enc.Encode(req)
}

func rawJSON(v interface{}) *json.RawMessage {
	if v == nil {
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	raw := json.RawMessage(data)
	return &raw
}

func (j *jsonrpc2) readLoop() {
	for {
		body, err := j.readMessage()
		if err != nil {
			j.readErr = err
			j.pendingMu.RLock()
			for _, ch := range j.pending {
				select {
				case ch <- nil:
				default:
				}
			}
			j.pendingMu.RUnlock()
			return
		}
		var msg rpcMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			continue
		}
		if msg.ID != nil {
			j.pendingMu.RLock()
			ch := j.pending[*msg.ID]
			j.pendingMu.RUnlock()
			if ch != nil {
				var send *json.RawMessage
				if msg.Error != nil {
					send = rawJSON(msg.Error)
				} else {
					send = msg.Result
				}
				select {
				case ch <- send:
				default:
				}
			}
		}
	}
}

// Close closes the underlying connection.
func (j *jsonrpc2) Close() error {
	return j.conn.Close()
}
