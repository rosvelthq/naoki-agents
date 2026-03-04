package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// jsonrpc2 implements JSON-RPC 2.0 over a stream (stdin/stdout).
// Message format: "Content-Length: <n>\r\n\r\n<json body>"
type jsonrpc2 struct {
	conn     io.ReadWriteCloser
	enc      *json.Encoder
	r        *bufio.Reader
	reqID    int
	reqMu    sync.Mutex
	pending  map[int]chan *json.RawMessage
	pendingMu sync.RWMutex
	readErr  error
	readOnce sync.Once
}

func newJSONRPC2(conn io.ReadWriteCloser) *jsonrpc2 {
	return &jsonrpc2{
		conn:    conn,
		enc:     json.NewEncoder(&contentLengthWriter{w: conn}),
		r:       bufio.NewReader(conn),
		pending: make(map[int]chan *json.RawMessage),
	}
}

// contentLengthWriter wraps writes with "Content-Length: n\r\n\r\n"
type contentLengthWriter struct {
	w io.Writer
}

func (c *contentLengthWriter) Write(p []byte) (n int, err error) {
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(p))
	if _, err = c.w.Write([]byte(header)); err != nil {
		return 0, err
	}
	return c.w.Write(p)
}

// readMessage reads one LSP message (Content-Length header + body), returns the body bytes.
func (j *jsonrpc2) readMessage() ([]byte, error) {
	var contentLen int
	for {
		line, err := j.r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSuffix(line, "\r\n")
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				if n, e := strconv.Atoi(strings.TrimSpace(parts[1])); e == nil && n > 0 && n <= 64*1024*1024 {
					contentLen = n
				}
			}
		}
	}
	if contentLen == 0 {
		return nil, io.EOF
	}
	buf := make([]byte, contentLen)
	if _, err := io.ReadFull(j.r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// lspMessage is the generic envelope for LSP JSON-RPC messages
type lspMessage struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *int              `json:"id,omitempty"`
	Method  string            `json:"method,omitempty"`
	Params  *json.RawMessage  `json:"params,omitempty"`
	Result  *json.RawMessage  `json:"result,omitempty"`
	Error   *lspError         `json:"error,omitempty"`
}

type lspError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (j *jsonrpc2) nextID() int {
	j.reqMu.Lock()
	defer j.reqMu.Unlock()
	j.reqID++
	return j.reqID
}

// Call sends a request and blocks until the response (or error) is received.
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

	req := lspMessage{JSONRPC: "2.0", ID: &id, Method: method, Params: rawMessage(params)}
	if err := j.enc.Encode(req); err != nil {
		return nil, err
	}

	j.readOnce.Do(func() { go j.readLoop() })

	raw := <-ch
	if raw == nil && j.readErr != nil {
		return nil, j.readErr
	}
	if raw != nil && j.decodedError(raw) != nil {
		return nil, j.decodedError(raw)
	}
	return raw, nil
}

func (j *jsonrpc2) decodedError(raw *json.RawMessage) error {
	var e lspError
	if json.Unmarshal(*raw, &e) == nil && e.Message != "" {
		return fmt.Errorf("LSP error %d: %s", e.Code, e.Message)
	}
	return nil
}

// Notify sends a notification (no response expected).
func (j *jsonrpc2) Notify(method string, params interface{}) error {
	req := lspMessage{JSONRPC: "2.0", Method: method, Params: rawMessage(params)}
	return j.enc.Encode(req)
}

func rawMessage(v interface{}) *json.RawMessage {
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
				select { case ch <- nil: default: }
			}
			j.pendingMu.RUnlock()
			return
		}
		var msg lspMessage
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
					send = rawMessage(msg.Error)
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
