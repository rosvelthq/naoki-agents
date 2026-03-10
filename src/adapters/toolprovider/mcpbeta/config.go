package mcpbeta

// ServerConfig defines how to connect to an MCP server.
type ServerConfig struct {
	Command  string            `json:"command"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Disabled bool              `json:"disabled,omitempty"`
}

// Config holds configuration for all MCP servers.
type Config struct {
	Servers map[string]ServerConfig `json:"servers"`
}
