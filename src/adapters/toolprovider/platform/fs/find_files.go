package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"naokiagents/core/domain/tool"
)

type findFilesArgs struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path,omitempty"`
}

func FindFilesDefinition() tool.Tool {
	return tool.Tool{
		Name:        "find_files",
		Description: "Find files matching a glob pattern.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"pattern": {"type": "string", "description": "Glob pattern to match filenames"},
				"path":    {"type": "string", "description": "Directory to search (default: \".\")"}
			},
			"required": ["pattern"]
		}`)),
	}
}

func NewFindFilesHandler(root string) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args findFilesArgs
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

		var matches []string
		walkErr := filepath.WalkDir(absPath, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // skip errors
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}

			matched, _ := filepath.Match(args.Pattern, filepath.Base(path))
			if matched {
				relPath, _ := filepath.Rel(root, path)
				matches = append(matches, relPath)
			}
			return nil
		})
		if walkErr != nil {
			return "", fmt.Errorf("walking directory: %w", walkErr)
		}

		if len(matches) == 0 {
			return "No files found.", nil
		}
		return strings.Join(matches, "\n"), nil
	}
}
