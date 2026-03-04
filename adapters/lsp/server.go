package lsp

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Server represents a single language server process (e.g. gopls, typescript-language-server).
type Server struct {
	cmd    *exec.Cmd
	rpc    *jsonrpc2
	rootURI string
	lang   string
	opened map[string]bool // uri -> true if didOpen sent
	mu     sync.Mutex
}

// Start starts the language server process and performs the initialize handshake.
// rootPath is the project root directory (absolute). lang is the language id (e.g. "go", "typescript").
func Start(command string, args []string, rootPath string, lang string) (*Server, error) {
	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, err
	}
	rootURI := pathToURI(absRoot)

	cmd := exec.Command(command, args...)
	cmd.Dir = absRoot
	cmd.Env = os.Environ()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	conn := &streamConn{stdin: stdin, stdout: stdout}
	rpc := newJSONRPC2(conn)

	// initialize
	initParams := map[string]interface{}{
		"processId": cmd.Process.Pid,
		"rootUri":   rootURI,
		"capabilities": map[string]interface{}{
			"textDocument": map[string]interface{}{
				"synchronization": map[string]interface{}{"dynamicRegistration": true},
				"definition":      map[string]interface{}{"dynamicRegistration": true},
				"references":      map[string]interface{}{"dynamicRegistration": true},
				"hover":           map[string]interface{}{"dynamicRegistration": true},
				"rename":          map[string]interface{}{"dynamicRegistration": true},
			},
			"workspace": map[string]interface{}{
				"workspaceFolders": true,
			},
		},
		"workspaceFolders": []map[string]interface{}{
			{"uri": rootURI, "name": filepath.Base(absRoot)},
		},
	}
	_, err = rpc.Call("initialize", initParams)
	if err != nil {
		_ = rpc.Close()
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("initialize: %w", err)
	}
	if err := rpc.Notify("initialized", map[string]interface{}{}); err != nil {
		_ = rpc.Close()
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("initialized: %w", err)
	}

	s := &Server{
		cmd:     cmd,
		rpc:     rpc,
		rootURI: rootURI,
		lang:    lang,
		opened:  make(map[string]bool),
	}
	return s, nil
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

func pathToURI(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return "file://" + path
}

func uriToPath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", err
	}
	if u.Scheme != "file" {
		return "", fmt.Errorf("unsupported URI scheme: %s", u.Scheme)
	}
	return filepath.FromSlash(u.Path), nil
}

// EnsureOpen sends textDocument/didOpen for the file if not already sent.
// content is the full file text.
func (s *Server) EnsureOpen(uri string, content string) error {
	s.mu.Lock()
	if s.opened[uri] {
		s.mu.Unlock()
		return nil
	}
	s.opened[uri] = true
	s.mu.Unlock()

	return s.rpc.Notify("textDocument/didOpen", map[string]interface{}{
		"textDocument": map[string]interface{}{
			"uri":        uri,
			"languageId": s.lang,
			"version":    1,
			"text":       content,
		},
	})
}

// GotoDefinition returns the definition location(s) for the symbol at the given position.
// line and character are 0-based. Returns raw JSON result bytes or error.
func (s *Server) GotoDefinition(uri string, line, character int) ([]byte, error) {
	raw, err := s.rpc.Call("textDocument/definition", map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri},
		"position":     map[string]interface{}{"line": line, "character": character},
	})
	if err != nil || raw == nil {
		return nil, err
	}
	return []byte(*raw), nil
}

// References returns all references to the symbol at the given position.
func (s *Server) References(uri string, line, character int) ([]byte, error) {
	raw, err := s.rpc.Call("textDocument/references", map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri},
		"position":     map[string]interface{}{"line": line, "character": character},
		"context":      map[string]interface{}{"includeDeclaration": true},
	})
	if err != nil || raw == nil {
		return nil, err
	}
	return []byte(*raw), nil
}

// Hover returns hover info (e.g. type and docs) at the given position.
func (s *Server) Hover(uri string, line, character int) ([]byte, error) {
	raw, err := s.rpc.Call("textDocument/hover", map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri},
		"position":     map[string]interface{}{"line": line, "character": character},
	})
	if err != nil || raw == nil {
		return nil, err
	}
	return []byte(*raw), nil
}

// Rename returns the workspace edit for renaming the symbol at the given position.
func (s *Server) Rename(uri string, line, character int, newName string) ([]byte, error) {
	raw, err := s.rpc.Call("textDocument/rename", map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri},
		"position":     map[string]interface{}{"line": line, "character": character},
		"newName":      newName,
	})
	if err != nil || raw == nil {
		return nil, err
	}
	return []byte(*raw), nil
}

// Diagnostics requests diagnostics for the document (LSP 3.17 textDocument/diagnostic).
// Some servers only push diagnostics; this may return "not supported".
func (s *Server) Diagnostics(uri string) ([]byte, error) {
	raw, err := s.rpc.Call("textDocument/diagnostic", map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri},
	})
	if err != nil || raw == nil {
		return nil, err
	}
	return []byte(*raw), nil
}

// Close stops the language server process.
func (s *Server) Close() error {
	_ = s.rpc.Close()
	if s.cmd != nil && s.cmd.Process != nil {
		return s.cmd.Process.Kill()
	}
	return nil
}
