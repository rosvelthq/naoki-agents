package lsp

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Client manages language server processes and routes LSP requests.
type Client struct {
	config Config
	servers map[string]*Server // key: rootURI+":"+lang
	mu     sync.Mutex
}

// NewClient creates a new LSP client with the given config.
func NewClient(config Config) *Client {
	return &Client{
		config: config,
		servers: make(map[string]*Server),
	}
}

// getOrStart returns a running server for the given root and language, starting one if needed.
func (c *Client) getOrStart(rootPath, lang string) (*Server, error) {
	if lang == "" {
		return nil, fmt.Errorf("language not detected for path (add go.mod, package.json, or use .go/.ts/.py extension)")
	}
	command, args, ok := c.config.ServerCommand(lang)
	if !ok {
		return nil, fmt.Errorf("no language server configured for %q", lang)
	}
	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, err
	}
	key := absRoot + ":" + lang
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.servers[key]; ok {
		return s, nil
	}
	s, err := Start(command, args, absRoot, lang)
	if err != nil {
		return nil, err
	}
	c.servers[key] = s
	return s, nil
}

func absPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

// RootForPath returns a project root directory for the given file path (e.g. directory containing go.mod).
func RootForPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	dir := filepath.Dir(abs)
	for {
		if dir == "" || dir == "." || dir == string(filepath.Separator) {
			return filepath.Dir(abs)
		}
		for _, name := range []string{"go.mod", "package.json", "pyproject.toml", "pyrightconfig.json", "Cargo.toml"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return filepath.Dir(abs)
}

// EnsureFileOpen reads the file and sends didOpen so the server has its content.
func (c *Client) EnsureFileOpen(server *Server, path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	uri := pathToURI(path)
	return server.EnsureOpen(uri, string(content))
}

// GotoDefinition runs textDocument/definition for the given path and 1-based line/column.
// path can be absolute or relative to the current working directory.
func (c *Client) GotoDefinition(path string, line, column int) ([]byte, error) {
	path = absPath(path)
	root := RootForPath(path)
	lang := DetectLanguage(root, path)
	s, err := c.getOrStart(root, lang)
	if err != nil {
		return nil, err
	}
	if err := c.EnsureFileOpen(s, path); err != nil {
		return nil, err
	}
	uri := pathToURI(path)
	// LSP uses 0-based line and character
	return s.GotoDefinition(uri, line-1, column-1)
}

// FindReferences runs textDocument/references.
func (c *Client) FindReferences(path string, line, column int) ([]byte, error) {
	path = absPath(path)
	root := RootForPath(path)
	lang := DetectLanguage(root, path)
	s, err := c.getOrStart(root, lang)
	if err != nil {
		return nil, err
	}
	if err := c.EnsureFileOpen(s, path); err != nil {
		return nil, err
	}
	uri := pathToURI(path)
	return s.References(uri, line-1, column-1)
}

// Hover runs textDocument/hover.
func (c *Client) Hover(path string, line, column int) ([]byte, error) {
	path = absPath(path)
	root := RootForPath(path)
	lang := DetectLanguage(root, path)
	s, err := c.getOrStart(root, lang)
	if err != nil {
		return nil, err
	}
	if err := c.EnsureFileOpen(s, path); err != nil {
		return nil, err
	}
	uri := pathToURI(path)
	return s.Hover(uri, line-1, column-1)
}

// Rename runs textDocument/rename.
func (c *Client) Rename(path string, line, column int, newName string) ([]byte, error) {
	path = absPath(path)
	root := RootForPath(path)
	lang := DetectLanguage(root, path)
	s, err := c.getOrStart(root, lang)
	if err != nil {
		return nil, err
	}
	if err := c.EnsureFileOpen(s, path); err != nil {
		return nil, err
	}
	uri := pathToURI(path)
	return s.Rename(uri, line-1, column-1, newName)
}

// GetDiagnostics runs textDocument/diagnostic for the file.
func (c *Client) GetDiagnostics(path string) ([]byte, error) {
	path = absPath(path)
	root := RootForPath(path)
	lang := DetectLanguage(root, path)
	s, err := c.getOrStart(root, lang)
	if err != nil {
		return nil, err
	}
	if err := c.EnsureFileOpen(s, path); err != nil {
		return nil, err
	}
	uri := pathToURI(path)
	return s.Diagnostics(uri)
}

// Close closes all started language servers.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.servers {
		_ = s.Close()
	}
	c.servers = make(map[string]*Server)
}
