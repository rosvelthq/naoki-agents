package lsp

import "os/exec"

// Config holds paths to language server executables. Empty means "look in PATH".
type Config struct {
	GoplsPath   string // e.g. "gopls" or "/usr/bin/gopls"
	TsServerPath string // e.g. "typescript-language-server" or "ts-server"
	PyrightPath  string // e.g. "pyright-langserver" or "pyright"
}

// DefaultConfig returns a config that uses server names from PATH.
func DefaultConfig() Config {
	return Config{
		GoplsPath:    "gopls",
		TsServerPath: "typescript-language-server",
		PyrightPath:  "pyright-langserver",
	}
}

// ServerCommand returns the command and args to start the language server for lang.
func (c Config) ServerCommand(lang string) (command string, args []string, ok bool) {
	switch lang {
	case "go":
		cmd := c.GoplsPath
		if cmd == "" {
			cmd = "gopls"
		}
		return cmd, []string{}, true
	case "typescript", "javascript":
		cmd := c.TsServerPath
		if cmd == "" {
			cmd = "typescript-language-server"
		}
		return cmd, []string{"--stdio"}, true
	case "python":
		cmd := c.PyrightPath
		if cmd == "" {
			cmd = "pyright-langserver"
		}
		return cmd, []string{"--stdio"}, true
	default:
		return "", nil, false
	}
}

// Available returns true if the language server for lang is available (in PATH or configured).
func (c Config) Available(lang string) bool {
	command, _, ok := c.ServerCommand(lang)
	if !ok {
		return false
	}
	path, err := exec.LookPath(command)
	return err == nil && path != ""
}
