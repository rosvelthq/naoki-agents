package fs

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"naokiagents/core/domain/tool"
)

type searchFilesArgs struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path,omitempty"`
	Include string `json:"include,omitempty"`
	Exclude string `json:"exclude,omitempty"`
}

func SearchFilesDefinition() tool.Tool {
	return tool.Tool{
		Name:        "search_files",
		Description: "Search file contents using a regex pattern. Returns matching lines with file paths and line numbers.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"pattern": {"type": "string", "description": "Regex pattern to search for"},
				"path":    {"type": "string", "description": "Directory to search (default: \".\")"},
				"include": {"type": "string", "description": "Glob filter for filenames (e.g. \"*.go\")"},
				"exclude": {"type": "string", "description": "Comma-separated glob patterns to exclude paths (e.g. \"test/*,*.min.js\")"}
			},
			"required": ["pattern"]
		}`)),
		ReadOnly: true,
	}
}

func NewSearchFilesHandler(root string) func(ctx context.Context, raw json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args searchFilesArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		re, err := regexp.Compile(args.Pattern)
		if err != nil {
			return "", fmt.Errorf("invalid regex: %w", err)
		}

		rel := args.Path
		if rel == "" {
			rel = "."
		}

		absPath, err := tool.ValidatePath(root, rel)
		if err != nil {
			return "", err
		}

		var b strings.Builder
		count := 0

		walkErr := walkWithFilter(root, absPath, parseExcludes(args.Exclude), ctx,
			func(path, relPath string, d os.DirEntry) error {
				if count >= tool.MaxGrepResults {
					return filepath.SkipAll
				}

				if args.Include != "" {
					matched, _ := filepath.Match(args.Include, filepath.Base(path))
					if !matched {
						return nil
					}
				}

				f, err := os.Open(path)
				if err != nil {
					return nil // skip unreadable files
				}
				defer f.Close()

				scanner := bufio.NewScanner(f)
				lineNum := 0
				for scanner.Scan() && count < tool.MaxGrepResults {
					lineNum++
					line := scanner.Text()
					if re.MatchString(line) {
						fmt.Fprintf(&b, "%s:%d:%s\n", relPath, lineNum, line)
						count++
					}
				}
				return nil
			})
		if walkErr != nil {
			return "", fmt.Errorf("searching: %w", walkErr)
		}

		if count == 0 {
			return "No matches found.", nil
		}
		if count >= tool.MaxGrepResults {
			fmt.Fprintf(&b, "[%d more results omitted]\n", count-tool.MaxGrepResults)
		}
		return b.String(), nil
	}
}
