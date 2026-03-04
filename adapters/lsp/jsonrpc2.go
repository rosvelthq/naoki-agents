package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

// Conn is a JSON-RPC 2.0 client over a bidirectional stream (e.g. stdin/stdout of a process).
type Conn struct {
	reader *bufio.Reader
	writer io.Writer
	mu     sync.Mutex
	id     atomic.Uint64
	pending map[uint64]chan []byte
	pendingMu sync.Mutex
	closed  int32
}

// NewConn creates a JSON-RPC 2.0 connection. Caller must provide a stream that supports
// reading and writing (e.g. stdio pipe to a subprocess). The Content-Length header
// protocol is used for framing (LSP standard).
func NewConn(rw io.ReadWriteCloser) *Conn {
	c := &Conn{
		reader:  bufio.NewReader(rw),
		writer:  rw,
		pending: make(map[uint64]chan []byte),
	}
	go c.readLoop()
	return c
}

// jsonrpc2Request is the outgoing request format.
type jsonrpc2Request struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      uint64      `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// jsonrpc2Response is the incoming response format.
type jsonrpc2Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *uint64         `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Call sends a request and blocks until the response is received. result is decoded into out.
func (c *Conn) Call(method string, params interface{}, out interface{}) error {
	id := c.id.Add(1)
	ch := make(chan []byte, 1)
	c.pendingMu.Lock()
	if c.pending == nil {
		c.pendingMu.Unlock()
		return fmt.Errorf("conn closed")
	}
	c.pending[id] = ch
	c.pendingMu.Unlock()

	req := jsonrpc2Request{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}
	body, err := json.Marshal(req)
	if err != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return err
	}
	msg := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)

	c.mu.Lock()
	_, err = c.writer.Write([]byte(msg))
	c.mu.Unlock()
	if err != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return err
	}

	raw := <-ch
	c.pendingMu.Lock()
	delete(c.pending, id)
	c.pendingMu.Unlock()

	var resp jsonrpc2Response
	if err := json.Unmarshal(raw, &resp); err != nil {
		return err
	}
	if resp.Error != nil {
		return fmt.Errorf("LSP error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	if out != nil && len(resp.Result) > 0 {
		return json.Unmarshal(resp.Result, out)
	}
	return nil
}

// Notify sends a notification (no response expected).
func (c *Conn) Notify(method string, params interface{}) error {
	body, err := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	c.mu.Lock()
	_, err = c.writer.Write([]byte(msg))
	c.mu.Unlock()
	return err
}

func (c *Conn) readLoop() {
	for {
		// LSP: Content-Length: N\r\n\r\n{json}
		var contentLen int
		for {
			line, err := c.reader.ReadBytes('\n')
			if err != nil {
				return
			}
			if len(line) >= 16 && string(line[:15]) == "Content-Length: " {
				_, _ = fmt.Sscanf(string(line[15:]), "%d", &contentLen)
				break
			}
		}
		// Consume \r\n after header
		_, _ = c.reader.Discard(2)
		raw := make([]byte, contentLen)
		if _, err := io.ReadFull(c.reader, raw); err != nil {
			return
		}
		var resp jsonrpc2Response
		if err := json.Unmarshal(raw, &resp); err != nil {
			continue
		}
		if resp.ID != nil {
			c.pendingMu.Lock()
			if ch, ok := c.pending[*resp.ID]; ok {
				c.pendingMu.Unlock()
				ch <- raw
			} else {
				c.pendingMu.Unlock()
			}
		}
	}
}
