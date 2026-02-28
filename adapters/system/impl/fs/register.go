package fs

import (
	"codara/core/domain"
	"codara/core/ports"
)

// RegisterFilesystem registers all filesystem tools with the registry.
func RegisterFilesystem(r ports.ToolRegistry) {
	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "read_file",
			Category:    "filesystem",
			Description: "Read a file. Optionally restrict to a line range (1-indexed).",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "File path (absolute or relative to cwd).", Required: true},
				{Name: "start_line", Type: "integer", Description: "First line to return (1-indexed). Omit to start from beginning."},
				{Name: "end_line", Type: "integer", Description: "Last line to return (inclusive). Omit to read until EOF."},
			},
		},
		Execute: readFile,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "write_file",
			Category:    "filesystem",
			Description: "Create or overwrite a file. Parent directories are created automatically.",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "Destination file path.", Required: true},
				{Name: "content", Type: "string", Description: "Full file content to write.", Required: true},
			},
		},
		Execute: writeFile,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "edit_file",
			Category:    "filesystem",
			Description: "Surgical string replacement inside a file. Fails if old_string is not found or appears more than once unless replace_all is true.",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "File to edit.", Required: true},
				{Name: "old_string", Type: "string", Description: "Exact text to find.", Required: true},
				{Name: "new_string", Type: "string", Description: "Replacement text.", Required: true},
				{Name: "replace_all", Type: "boolean", Description: "Replace every occurrence (default false)."},
			},
		},
		Execute: editFile,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "list_directory",
			Category:    "filesystem",
			Description: "List files and directories in a tree structure. Respects common ignores (.git, node_modules, etc.).",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "Directory to list (default: cwd).", Required: true},
				{Name: "depth", Type: "integer", Description: "Max depth to recurse (default 3, max 10)."},
			},
		},
		Execute: listDirectory,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "search_files",
			Category:    "filesystem",
			Description: "Search file contents by regex pattern (uses ripgrep when available, else recursive Go search).",
			Parameters: []domain.ParamSpec{
				{Name: "pattern", Type: "string", Description: "Regex search pattern.", Required: true},
				{Name: "path", Type: "string", Description: "Directory or file to search (default: cwd)."},
				{Name: "include", Type: "string", Description: "Glob filter for filenames, e.g. \"*.go\"."},
			},
		},
		Execute: searchFiles,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "find_files",
			Category:    "filesystem",
			Description: "Find files by glob pattern (e.g. \"**/*.go\"). Supports ** for recursive matching.",
			Parameters: []domain.ParamSpec{
				{Name: "pattern", Type: "string", Description: "Glob pattern to match.", Required: true},
				{Name: "path", Type: "string", Description: "Root directory (default: cwd)."},
			},
		},
		Execute: findFiles,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "delete_file",
			Category:    "filesystem",
			Description: "Delete a file or empty directory.",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "Path to delete.", Required: true},
			},
		},
		Execute: deleteFile,
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "file_info",
			Category:    "filesystem",
			Description: "Return metadata for a file: size, permissions, modification time.",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "File path.", Required: true},
			},
		},
		Execute: fileInfo,
	})
}
