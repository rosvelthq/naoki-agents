package mcp

import (
	"encoding/json"
	"os"
	"sort"
)

// ServerEntry describes how to connect to one MCP server (stdio or HTTP).
// For stdio: set Command (and optional Args, Env). For HTTP: set URL (and optional Headers).
type ServerEntry struct {
	Name    string            `json:"name"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     []string          `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// StdioEntry is the per-server config used in the mcpServers format (VSCode / Claude Code / Cursor).
// Env is optional; keys and values support ${VAR} expansion.
type StdioEntry struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// Config holds the set of MCP servers to connect to.
// Supports two formats:
//   - "servers": array of ServerEntry (name, command/args or url/headers)
//   - "mcpServers": map of name -> StdioEntry (command, args, optional env) — same as VSCode/Claude Code/Cursor
type Config struct {
	Servers    []ServerEntry           `json:"servers,omitempty"`
	MCPServers map[string]StdioEntry   `json:"mcpServers,omitempty"`
}

// DefaultConfig returns an empty config (no pre-configured servers).
func DefaultConfig() Config {
	return Config{}
}

// ServerNames returns the sorted list of configured server names (for inclusion in system prompt).
func (cfg Config) ServerNames() []string {
	if len(cfg.MCPServers) > 0 {
		names := make([]string, 0, len(cfg.MCPServers))
		for name := range cfg.MCPServers {
			names = append(names, name)
		}
		sort.Strings(names)
		return names
	}
	names := make([]string, 0, len(cfg.Servers))
	for _, e := range cfg.Servers {
		names = append(names, e.Name)
	}
	sort.Strings(names)
	return names
}

// LoadConfig reads MCP server config from a JSON file.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// ConnectAll connects to all servers defined in the config (blocking).
// Returns the number of successfully connected servers.
// Args, env, URL, and header values may use ${VAR} and are expanded via os.ExpandEnv.
// If mcpServers is set, uses that (stdio only). Otherwise uses servers (stdio or HTTP per entry).
func (cfg Config) ConnectAll(client *Client) (int, error) {
	connected := 0
	if len(cfg.MCPServers) > 0 {
		for name, entry := range cfg.MCPServers {
			if err := cfg.connectOne(client, name, entry, nil); err != nil {
				return connected, err
			}
			connected++
		}
		return connected, nil
	}
	for _, entry := range cfg.Servers {
		if err := cfg.connectOne(client, entry.Name, StdioEntry{}, &entry); err != nil {
			return connected, err
		}
		connected++
	}
	return connected, nil
}

// ConnectAllBackground starts connecting to all config servers in the background.
// Returns immediately; connections are attempted in goroutines. Use ConnectOne for
// on-demand connect (e.g. when auth is required and must run in foreground).
func (cfg Config) ConnectAllBackground(client *Client) {
	if len(cfg.MCPServers) > 0 {
		for name, entry := range cfg.MCPServers {
			name, entry := name, entry
			go func() {
				_ = cfg.connectOne(client, name, entry, nil)
			}()
		}
		return
	}
	for _, entry := range cfg.Servers {
		entry := entry
		go func() {
			_ = cfg.connectOne(client, entry.Name, StdioEntry{}, &entry)
		}()
	}
}

// ConnectOne connects a single server by name from the config. Used for lazy connect
// when the user first uses that server (e.g. so auth can be triggered in foreground).
// Returns nil if the server is already connected or if name is not in config.
func (cfg Config) ConnectOne(client *Client, name string) error {
	if client.Server(name) != nil {
		return nil
	}
	if len(cfg.MCPServers) > 0 {
		entry, ok := cfg.MCPServers[name]
		if !ok {
			return nil
		}
		return cfg.connectOne(client, name, entry, nil)
	}
	for _, entry := range cfg.Servers {
		if entry.Name == name {
			return cfg.connectOne(client, name, StdioEntry{}, &entry)
		}
	}
	return nil
}

// connectOne performs a single connection (stdio or HTTP). Caller must hold no client lock.
func (cfg Config) connectOne(client *Client, name string, stdio StdioEntry, srv *ServerEntry) error {
	if srv != nil {
		if srv.URL != "" {
			url := os.ExpandEnv(srv.URL)
			headers := expandMap(srv.Headers)
			_, err := client.ConnectURL(name, url, headers)
			return err
		}
		args := expandSlice(srv.Args)
		env := expandSlice(srv.Env)
		_, err := client.Connect(name, srv.Command, args, env)
		return err
	}
	args := expandSlice(stdio.Args)
	env := stdioEnvSlice(stdio.Env)
	_, err := client.Connect(name, stdio.Command, args, env)
	return err
}

func expandSlice(s []string) []string {
	if len(s) == 0 {
		return s
	}
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = os.ExpandEnv(v)
	}
	return out
}

func expandMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return m
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = os.ExpandEnv(v)
	}
	return out
}

// stdioEnvSlice converts mcpServers-style env map to "KEY=value" slice and expands ${VAR}.
func stdioEnvSlice(m map[string]string) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+os.ExpandEnv(v))
	}
	return out
}
