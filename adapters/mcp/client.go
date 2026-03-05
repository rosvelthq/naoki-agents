package mcp

import (
	"fmt"
	"sort"
	"sync"
)

// Client manages multiple MCP server connections.
type Client struct {
	servers map[string]*Server
	mu      sync.Mutex
}

// NewClient creates an MCP client with no connected servers.
func NewClient() *Client {
	return &Client{servers: make(map[string]*Server)}
}

// Connect spawns an MCP server (stdio) and performs the initialize handshake.
// name must be unique across connected servers.
func (c *Client) Connect(name, command string, args []string, env []string) (*Server, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.servers[name]; ok {
		return nil, fmt.Errorf("server %q already connected", name)
	}
	s, err := StartServer(name, command, args, env)
	if err != nil {
		return nil, err
	}
	c.servers[name] = s
	return s, nil
}

// ConnectURL connects to an MCP server over HTTP and performs the initialize handshake.
// name must be unique. url is the MCP endpoint; headers are optional (e.g. Authorization).
func (c *Client) ConnectURL(name, url string, headers map[string]string) (*Server, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.servers[name]; ok {
		return nil, fmt.Errorf("server %q already connected", name)
	}
	s, err := StartServerHTTP(name, url, headers)
	if err != nil {
		return nil, err
	}
	c.servers[name] = s
	return s, nil
}

// Disconnect shuts down a connected server by name.
func (c *Client) Disconnect(name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	s, ok := c.servers[name]
	if !ok {
		return fmt.Errorf("server %q not connected", name)
	}
	delete(c.servers, name)
	return s.Close()
}

// Server returns a connected server by name, or nil.
func (c *Client) Server(name string) *Server {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.servers[name]
}

// ServerNames returns sorted names of all connected servers.
func (c *Client) ServerNames() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := make([]string, 0, len(c.servers))
	for name := range c.servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ListTools queries tools from a specific server.
func (c *Client) ListTools(serverName string) ([]ToolDef, error) {
	c.mu.Lock()
	s, ok := c.servers[serverName]
	c.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("server %q not connected", serverName)
	}
	return s.ListTools()
}

// ListAllTools queries tools from all connected servers. Returns a map of server name to tools.
func (c *Client) ListAllTools() (map[string][]ToolDef, error) {
	c.mu.Lock()
	names := make([]string, 0, len(c.servers))
	for n := range c.servers {
		names = append(names, n)
	}
	c.mu.Unlock()

	result := make(map[string][]ToolDef, len(names))
	for _, name := range names {
		tools, err := c.ListTools(name)
		if err != nil {
			return nil, fmt.Errorf("server %q: %w", name, err)
		}
		result[name] = tools
	}
	return result, nil
}

// CallTool invokes a tool on the specified server.
func (c *Client) CallTool(serverName, toolName string, arguments map[string]any) (*ToolCallResponse, error) {
	c.mu.Lock()
	s, ok := c.servers[serverName]
	c.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("server %q not connected", serverName)
	}
	return s.CallTool(toolName, arguments)
}

// Close disconnects all servers.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.servers {
		_ = s.Close()
	}
	c.servers = make(map[string]*Server)
}
