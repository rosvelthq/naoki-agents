package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// httpRPC sends JSON-RPC 2.0 requests via HTTP POST (one request per Call/Notify).
type httpRPC struct {
	url     string
	headers map[string]string
	client  *http.Client
}

func newHTTPRPC(url string, headers map[string]string) *httpRPC {
	if headers == nil {
		headers = make(map[string]string)
	}
	return &httpRPC{
		url:     url,
		headers: headers,
		client:  &http.Client{},
	}
}

func (h *httpRPC) Call(method string, params interface{}) (*json.RawMessage, error) {
	req := rpcMessage{JSONRPC: "2.0", ID: intPtr(1), Method: method, Params: rawJSON(params)}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	reqObj, err := http.NewRequest(http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	reqObj.Header.Set("Content-Type", "application/json")
	reqObj.Header.Set("Accept", "application/json")
	for k, v := range h.headers {
		reqObj.Header.Set(k, v)
	}
	resp, err := h.client.Do(reqObj)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		slurp, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("MCP HTTP %d: %s", resp.StatusCode, string(slurp))
	}
	dec := json.NewDecoder(resp.Body)
	var msg rpcMessage
	if err := dec.Decode(&msg); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if msg.Error != nil {
		return nil, fmt.Errorf("MCP error %d: %s", msg.Error.Code, msg.Error.Message)
	}
	return msg.Result, nil
}

func (h *httpRPC) Notify(method string, params interface{}) error {
	req := rpcMessage{JSONRPC: "2.0", Method: method, Params: rawJSON(params)}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	reqObj, err := http.NewRequest(http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	reqObj.Header.Set("Content-Type", "application/json")
	reqObj.Header.Set("Accept", "application/json")
	for k, v := range h.headers {
		reqObj.Header.Set(k, v)
	}
	resp, err := h.client.Do(reqObj)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("MCP HTTP %d", resp.StatusCode)
	}
	return nil
}

func (h *httpRPC) Close() error { return nil }

func intPtr(i int) *int { return &i }
