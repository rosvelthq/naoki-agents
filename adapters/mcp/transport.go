package mcp

import "encoding/json"

// rpcTransport is the interface for sending JSON-RPC messages (stdio or HTTP).
type rpcTransport interface {
	Call(method string, params interface{}) (result *json.RawMessage, err error)
	Notify(method string, params interface{}) error
	Close() error
}
