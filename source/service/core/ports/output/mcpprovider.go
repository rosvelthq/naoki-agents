package output

import (
	"context"
	"encoding/json"
)

// MCPServerEndpoint is a resolved, ready-to-dial MCP server. Headers
// already contain cleartext (secret refs resolved, OAuth token injected)
// — never persist or log this struct. It is produced lazily, per call,
// by the MCP servers service and lives only for the duration of the call.
type MCPServerEndpoint struct {
	Name    string
	URL     string
	Headers map[string]string
}

// MCPToolDescriptor is one tool advertised by a remote MCP server.
type MCPToolDescriptor struct {
	Name        string
	Description string
	InputSchema json.RawMessage // JSON Schema as published by the server
}

// MCPToolResult is the outcome of a tools/call. A tool-level error
// (IsError=true) is distinct from a transport/protocol error (returned
// as a Go error): the loop reports the former to the LLM without
// aborting.
type MCPToolResult struct {
	Content string // concatenated textual content
	IsError bool
}

// MCPProvider talks to remote MCP servers over streamable HTTP. It is
// stateless per call: the full endpoint (URL + resolved headers) travels
// in every call. Sessions, pooling and retries are the adapter's
// concern, not the port's.
//
// Timeout is governed by the caller's context (the loop's wall-clock
// budget). Implementations must apply the SSRF guard and sanitize errors
// (never leak headers or the full request — tool errors reach the LLM
// and the activity feed).
type MCPProvider interface {
	// ListTools performs initialize + tools/list against the endpoint.
	ListTools(ctx context.Context, ep MCPServerEndpoint) ([]MCPToolDescriptor, error)

	// CallTool performs initialize + tools/call. A transport/protocol
	// failure returns an error; a tool-reported failure returns a result
	// with IsError=true.
	CallTool(ctx context.Context, ep MCPServerEndpoint, tool string, args json.RawMessage) (MCPToolResult, error)
}
