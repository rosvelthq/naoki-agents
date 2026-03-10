package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"naokiagents/core/domain/tool"
)

type writeFileArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func WriteFileDefinition() tool.Tool {
	return tool.Tool{
		Name:        "write_file",
		Description: "Write content to a file. Creates parent directories if needed. Overwrites existing files.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"path":    {"type": "string", "description": "Relative file path"},
				"content": {"type": "string", "description": "File content to write"}
			},
			"required": ["path", "content"]
		}`)),
	}
}

func NewWriteFileHandler(root string) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args writeFileArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		absPath, err := tool.ValidatePath(root, args.Path)
		if err != nil {
			return "", err
		}

		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return "", fmt.Errorf("creating directories: %w", err)
		}

		if err := os.WriteFile(absPath, []byte(args.Content), 0o644); err != nil {
			return "", fmt.Errorf("writing file: %w", err)
		}

		return fmt.Sprintf("Wrote %d bytes to %s", len(args.Content), args.Path), nil
	}
}
