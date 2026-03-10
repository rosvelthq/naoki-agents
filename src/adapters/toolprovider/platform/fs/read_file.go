package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"naokiagents/core/domain/tool"
)

type readFileArgs struct {
	Path   string `json:"path"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

func ReadFileDefinition() tool.Tool {
	return tool.Tool{
		Name:        "read_file",
		Description: "Read file contents. Returns line-numbered output. Use offset/limit for large files.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"path":   {"type": "string", "description": "Relative file path"},
				"offset": {"type": "integer", "description": "Start line (1-based)"},
				"limit":  {"type": "integer", "description": "Max lines to return"}
			},
			"required": ["path"]
		}`)),
	}
}

func NewReadFileHandler(root string) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args readFileArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		absPath, err := tool.ValidatePath(root, args.Path)
		if err != nil {
			return "", err
		}

		data, err := os.ReadFile(absPath)
		if err != nil {
			return "", fmt.Errorf("reading file: %w", err)
		}

		lines := strings.Split(string(data), "\n")

		start := 0
		if args.Offset > 0 {
			start = args.Offset - 1 // convert 1-based to 0-based
		}
		if start > len(lines) {
			start = len(lines)
		}

		end := len(lines)
		if args.Limit > 0 && start+args.Limit < end {
			end = start + args.Limit
		}

		var b strings.Builder
		for i := start; i < end; i++ {
			fmt.Fprintf(&b, "%4d│%s\n", i+1, lines[i])
		}
		return b.String(), nil
	}
}
