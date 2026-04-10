package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"naokiagents/core/domain/tool"
)

type editFileArgs struct {
	Path    string `json:"path"`
	OldText string `json:"old_text"`
	NewText string `json:"new_text"`
}

func EditFileDefinition() tool.Tool {
	return tool.Tool{
		Name:        "edit_file",
		Description: "Replace the first occurrence of old_text with new_text in a file.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"path":     {"type": "string", "description": "Relative file path"},
				"old_text": {"type": "string", "description": "Text to find"},
				"new_text": {"type": "string", "description": "Replacement text"}
			},
			"required": ["path", "old_text", "new_text"]
		}`)),
	}
}

func NewEditFileHandler(root string) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args editFileArgs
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

		content := string(data)
		if !strings.Contains(content, args.OldText) {
			return "", fmt.Errorf("old_text not found in %s", args.Path)
		}

		updated := strings.Replace(content, args.OldText, args.NewText, 1)
		if err := os.WriteFile(absPath, []byte(updated), 0o644); err != nil {
			return "", fmt.Errorf("writing file: %w", err)
		}

		return fmt.Sprintf("Replaced text in %s", args.Path), nil
	}
}
