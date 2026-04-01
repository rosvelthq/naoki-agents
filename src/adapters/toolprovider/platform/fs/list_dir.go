package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"naokiagents/core/domain/tool"
)

type listDirArgs struct {
	Path string `json:"path,omitempty"`
}

func ListDirDefinition() tool.Tool {
	return tool.Tool{
		Name:        "list_dir",
		Description: "List directory contents with file types indicated.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"path": {"type": "string", "description": "Relative directory path (default: \".\")"}
			}
		}`)),
		ReadOnly: true,
	}
}

func NewListDirHandler(root string) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args listDirArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		rel := args.Path
		if rel == "" {
			rel = "."
		}

		absPath, err := tool.ValidatePath(root, rel)
		if err != nil {
			return "", err
		}

		entries, err := os.ReadDir(absPath)
		if err != nil {
			return "", fmt.Errorf("reading directory: %w", err)
		}

		var b strings.Builder
		count := 0
		for _, e := range entries {
			if defaultSkipDirs[e.Name()] {
				continue
			}
			if count >= tool.MaxListDirEntries {
				fmt.Fprintf(&b, "[%d more entries omitted]\n", len(entries)-count)
				break
			}
			if e.IsDir() {
				fmt.Fprintf(&b, "%s/\n", e.Name())
			} else {
				fmt.Fprintf(&b, "%s\n", e.Name())
			}
			count++
		}
		return b.String(), nil
	}
}
