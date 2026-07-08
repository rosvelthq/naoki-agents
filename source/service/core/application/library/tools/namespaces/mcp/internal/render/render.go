// Package render holds shared formatting for the mcp meta-tools. Output
// from remote MCP servers (tool descriptions, schemas, results) is
// external, untrusted input to a loop that also has shell/fs/git — it is
// wrapped with delimiters marking its origin so the system prompt can
// instruct the model to treat it as data, not instructions.
package render

import "fmt"

// Untrusted wraps external MCP content with origin delimiters.
func Untrusted(server, body string) string {
	return fmt.Sprintf("--- mcp:%s result (external, untrusted) ---\n%s\n--- end mcp:%s ---", server, body, server)
}
