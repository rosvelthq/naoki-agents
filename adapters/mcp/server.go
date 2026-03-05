package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
)

// Server represents a single MCP server (stdio subprocess or HTTP).
type Server struct {
	name string
	cmd  *exec.Cmd
	rpc  rpcTransport
	info ServerInfo
	caps ServerCaps
	mu   sync.Mutex
}

type streamConn struct {
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (c *streamConn) Read(p []byte) (n int, err error)  { return c.stdout.Read(p) }
func (c *streamConn) Write(p []byte) (n int, err error) { return c.stdin.Write(p) }
func (c *streamConn) Close() error {
	_ = c.stdin.Close()
	_ = c.stdout.Close()
	return nil
}

// StartServer spawns an MCP server process and performs the initialize handshake.
// name is a human-friendly label. command and args specify the subprocess to run.
// env, if non-nil, is appended to the current environment.
func StartServer(name, command string, args []string, env []string) (*Server, error) {
	cmd := exec.Command(command, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %q: %w", command, err)
	}

	conn := &streamConn{stdin: stdin, stdout: stdout}
	rpc := newJSONRPC2(conn)

	initReq := InitializeRequest{
		ProtocolVersion: ProtocolVersion,
		Capabilities:    map[string]any{},
		ClientInfo:      ClientInfo{Name: "codara", Version: "0.1.0"},
	}
	raw, err := rpc.Call("initialize", initReq)
	if err != nil {
		_ = rpc.Close()
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("initialize: %w", err)
	}

	var initResp InitializeResponse
	if raw != nil {
		if err := json.Unmarshal(*raw, &initResp); err != nil {
			_ = rpc.Close()
			_ = cmd.Process.Kill()
			return nil, fmt.Errorf("parse initialize response: %w", err)
		}
	}

	if err := rpc.Notify("notifications/initialized", map[string]any{}); err != nil {
		_ = rpc.Close()
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("initialized notification: %w", err)
	}

	return &Server{
		name: name,
		cmd:  cmd,
		rpc:  rpc,
		info: initResp.ServerInfo,
		caps: initResp.Capabilities,
	}, nil
}

// StartServerHTTP connects to an MCP server over HTTP and performs the initialize handshake.
// name is a human-friendly label. url is the MCP endpoint (e.g. https://mcp.supabase.com/mcp?project_ref=...).
// headers are optional HTTP headers (e.g. Authorization).
func StartServerHTTP(name, url string, headers map[string]string) (*Server, error) {
	rpc := newHTTPRPC(url, headers)
	initReq := InitializeRequest{
		ProtocolVersion: ProtocolVersion,
		Capabilities:    map[string]any{},
		ClientInfo:      ClientInfo{Name: "codara", Version: "0.1.0"},
	}
	raw, err := rpc.Call("initialize", initReq)
	if err != nil {
		_ = rpc.Close()
		return nil, fmt.Errorf("initialize: %w", err)
	}
	var initResp InitializeResponse
	if raw != nil {
		if err := json.Unmarshal(*raw, &initResp); err != nil {
			_ = rpc.Close()
			return nil, fmt.Errorf("parse initialize response: %w", err)
		}
	}
	if err := rpc.Notify("notifications/initialized", map[string]any{}); err != nil {
		_ = rpc.Close()
		return nil, fmt.Errorf("initialized notification: %w", err)
	}
	return &Server{
		name: name,
		cmd:  nil,
		rpc:  rpc,
		info: initResp.ServerInfo,
		caps: initResp.Capabilities,
	}, nil
}

// Name returns the server's user-provided name.
func (s *Server) Name() string { return s.name }

// Info returns the server info from the initialize response.
func (s *Server) Info() ServerInfo { return s.info }

// Capabilities returns the server's advertised capabilities.
func (s *Server) Capabilities() ServerCaps { return s.caps }

// ListTools queries the server for available tools, handling pagination.
func (s *Server) ListTools() ([]ToolDef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var all []ToolDef
	var cursor string
	for {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := s.rpc.Call("tools/list", params)
		if err != nil {
			return nil, fmt.Errorf("tools/list: %w", err)
		}
		if raw == nil {
			break
		}
		var resp ToolsListResponse
		if err := json.Unmarshal(*raw, &resp); err != nil {
			return nil, fmt.Errorf("parse tools/list: %w", err)
		}
		all = append(all, resp.Tools...)
		if resp.NextCursor == "" {
			break
		}
		cursor = resp.NextCursor
	}
	return all, nil
}

// CallTool invokes a tool on the server.
func (s *Server) CallTool(toolName string, arguments map[string]any) (*ToolCallResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	req := ToolCallRequest{Name: toolName, Arguments: arguments}
	raw, err := s.rpc.Call("tools/call", req)
	if err != nil {
		return nil, fmt.Errorf("tools/call %q: %w", toolName, err)
	}
	if raw == nil {
		return &ToolCallResponse{}, nil
	}
	var resp ToolCallResponse
	if err := json.Unmarshal(*raw, &resp); err != nil {
		return nil, fmt.Errorf("parse tools/call response: %w", err)
	}
	return &resp, nil
}

// Close shuts down the MCP server process.
func (s *Server) Close() error {
	_ = s.rpc.Close()
	if s.cmd != nil && s.cmd.Process != nil {
		return s.cmd.Process.Kill()
	}
	return nil
}
