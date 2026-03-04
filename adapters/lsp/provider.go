package lsp

import (
	"encoding/json"
	"fmt"
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

// Provider implements tools.Provider for LSP tools. If client is nil, no LSP tools are exposed.
type Provider struct {
	client *Client
}

// NewProvider returns a tools.Provider that exposes goto_definition, find_references, get_diagnostics, get_hover, rename_symbol.
// If client is nil, Specs() returns empty and Execute returns a "not configured" error for any LSP tool.
func NewProvider(client *Client) *Provider {
	return &Provider{client: client}
}

// Specs returns the LSP tool specs when client is set; otherwise nil.
func (p *Provider) Specs() []tools.Spec {
	if p.client == nil {
		return nil
	}
	return []tools.Spec{
		{
			Name:        "goto_definition",
			Category:    "lsp",
			Description: "Jump to where a symbol is defined. Uses the language server for the file's project.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Absolute or relative path to the source file.", Required: true},
				{Name: "line", Type: "integer", Description: "Line number (1-based) where the symbol appears.", Required: true},
				{Name: "column", Type: "integer", Description: "Column (1-based) where the symbol starts.", Required: true},
			},
		},
		{
			Name:        "find_references",
			Category:    "lsp",
			Description: "Find all usages of a symbol across the project.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Path to the file containing the symbol.", Required: true},
				{Name: "line", Type: "integer", Description: "Line number (1-based).", Required: true},
				{Name: "column", Type: "integer", Description: "Column (1-based).", Required: true},
			},
		},
		{
			Name:        "get_hover",
			Category:    "lsp",
			Description: "Get type signature and documentation for the symbol at a position.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Path to the file.", Required: true},
				{Name: "line", Type: "integer", Description: "Line number (1-based).", Required: true},
				{Name: "column", Type: "integer", Description: "Column (1-based).", Required: true},
			},
		},
		{
			Name:        "get_diagnostics",
			Category:    "lsp",
			Description: "Get errors and warnings from the language server for a file.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Path to the file.", Required: true},
			},
		},
		{
			Name:        "rename_symbol",
			Category:    "lsp",
			Description: "Rename a symbol and update all references (cross-file). Prefer asking the user before renaming.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Path to the file containing the symbol.", Required: true},
				{Name: "line", Type: "integer", Description: "Line number (1-based).", Required: true},
				{Name: "column", Type: "integer", Description: "Column (1-based).", Required: true},
				{Name: "new_name", Type: "string", Description: "New name for the symbol.", Required: true},
			},
		},
	}
}

// Execute runs the requested LSP tool.
func (p *Provider) Execute(call tools.Call) tools.Result {
	if p.client == nil {
		return tools.Fail(call.Tool, "LSP not configured")
	}
	pmap := call.Params
	path := params.PStr(pmap, "path")
	if path == "" && call.Tool != "get_diagnostics" {
		return tools.Fail(call.Tool, "path is required")
	}

	switch call.Tool {
	case "goto_definition":
		line := params.PInt(pmap, "line", 1)
		col := params.PInt(pmap, "column", 1)
		data, err := p.client.GotoDefinition(path, line, col)
		return formatLSPResult(call.Tool, data, err)
	case "find_references":
		line := params.PInt(pmap, "line", 1)
		col := params.PInt(pmap, "column", 1)
		data, err := p.client.FindReferences(path, line, col)
		return formatLSPResult(call.Tool, data, err)
	case "get_hover":
		line := params.PInt(pmap, "line", 1)
		col := params.PInt(pmap, "column", 1)
		data, err := p.client.Hover(path, line, col)
		return formatLSPResult(call.Tool, data, err)
	case "get_diagnostics":
		data, err := p.client.GetDiagnostics(path)
		return formatLSPResult(call.Tool, data, err)
	case "rename_symbol":
		line := params.PInt(pmap, "line", 1)
		col := params.PInt(pmap, "column", 1)
		newName := params.PStr(pmap, "new_name")
		if newName == "" {
			return tools.Fail(call.Tool, "new_name is required")
		}
		data, err := p.client.Rename(path, line, col, newName)
		return formatLSPResult(call.Tool, data, err)
	default:
		return tools.Fail(call.Tool, "unknown LSP tool")
	}
}

// SystemPrompt returns markdown documentation for LSP tools (for fallback / text mode).
func (p *Provider) SystemPrompt() string {
	if p.client == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("### Lsp\n\n")
	for _, s := range p.Specs() {
		b.WriteString(fmt.Sprintf("**%s** — %s\n", s.Name, s.Description))
		for _, param := range s.Parameters {
			req := ""
			if param.Required {
				req = ", required"
			}
			b.WriteString(fmt.Sprintf("  - `%s` (%s%s): %s\n", param.Name, param.Type, req, param.Description))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func formatLSPResult(tool string, data []byte, err error) tools.Result {
	if err != nil {
		return tools.Fail(tool, "%v", err)
	}
	if len(data) == 0 {
		return tools.Ok(tool, "(no result)")
	}
	// Pretty-print JSON for readability; fallback to raw
	var v interface{}
	if json.Unmarshal(data, &v) == nil {
		b, _ := json.MarshalIndent(v, "", "  ")
		if len(b) > 0 {
			return tools.Ok(tool, "%s", string(b))
		}
	}
	return tools.Ok(tool, "%s", string(data))
}
