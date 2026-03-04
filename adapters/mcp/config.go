package mcp

import (
	"encoding/json"
	"os"
)

// ServerEntry describes how to start one MCP server.
type ServerEntry struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Env     []string `json:"env,omitempty"`
}

// Config holds the set of MCP servers to connect to.
type Config struct {
	Servers []ServerEntry `json:"servers"`
}

// DefaultConfig returns an empty config (no pre-configured servers).
func DefaultConfig() Config {
	return Config{}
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

// ConnectAll connects to all servers defined in the config.
// Returns the number of successfully connected servers.
func (cfg Config) ConnectAll(client *Client) (int, error) {
	connected := 0
	for _, entry := range cfg.Servers {
		_, err := client.Connect(entry.Name, entry.Command, entry.Args, entry.Env)
		if err != nil {
			return connected, err
		}
		connected++
	}
	return connected, nil
}
