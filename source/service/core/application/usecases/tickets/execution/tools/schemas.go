package tools

import (
	"encoding/json"

	"naokiagents/service/core/ports/output"
)

// Schemas returns the tool catalog the agent sees on every SendMessage
// call. Order is stable so the model's prompt cache is not invalidated
// by ordering churn.
//
// Every workspace-bound tool requires a `workspace` argument naming one
// of the workspaces listed in the system prompt's `## Workspaces`
// section. The valid set is per-attempt and validated by the dispatcher
// at call time (the schema here does not enumerate it because the set
// varies by attempt).
func Schemas() []output.ToolSchema {
	return []output.ToolSchema{
		{
			Name:        "read_file",
			Description: "Read a UTF-8 text file from a workspace. Returns at most 64 KiB.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace": {"type": "string", "description": "Short workspace name from the system prompt's ## Workspaces catalog."},
					"path":      {"type": "string", "description": "Absolute or workspace-relative path."}
				},
				"required": ["workspace", "path"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "write_file",
			Description: "Write content to a file in a workspace, overwriting it. Parent directories are created.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace": {"type": "string"},
					"path":      {"type": "string"},
					"content":   {"type": "string"}
				},
				"required": ["workspace", "path", "content"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "apply_patch",
			Description: "Apply a unified diff (patch -p1) inside a workspace. Returns the count of files changed.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace": {"type": "string"},
					"diff":      {"type": "string", "description": "Unified diff."}
				},
				"required": ["workspace", "diff"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "list_dir",
			Description: "List entries of a directory inside a workspace. recursive=true descends, capped at 1000 entries.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace": {"type": "string"},
					"path":      {"type": "string"},
					"recursive": {"type": "boolean", "default": false}
				},
				"required": ["workspace", "path"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "grep",
			Description: "Search a workspace with ripgrep. Returns matched lines with file:line prefixes.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace": {"type": "string"},
					"pattern":   {"type": "string"},
					"path":      {"type": "string", "description": "Optional subdirectory to scope the search."},
					"glob":      {"type": "string", "description": "Optional ripgrep glob filter."}
				},
				"required": ["workspace", "pattern"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "run",
			Description: "Run a shell command inside a workspace. Default timeout 60s, hard cap 300s.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace":       {"type": "string"},
					"command":         {"type": "string"},
					"timeout_seconds": {"type": "integer", "minimum": 1, "maximum": 300}
				},
				"required": ["workspace", "command"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "git_status",
			Description: "Run `git status --porcelain` inside a workspace.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace": {"type": "string"}
				},
				"required": ["workspace"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "git_diff",
			Description: "Run `git diff [ref]` inside a workspace. Defaults to the recorded base SHA when ref is omitted.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace": {"type": "string"},
					"ref":       {"type": "string"}
				},
				"required": ["workspace"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "git_commit",
			Description: "Stage changes in a workspace and create one commit as naoki[bot]. With `paths` set, only those paths are staged; otherwise everything is staged. Pre-commit hooks run — failures come back as feedback so you can fix and retry. Returns the new HEAD SHA and any still-uncommitted changes.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"workspace":   {"type": "string"},
					"message":     {"type": "string", "description": "Commit subject (and optional body, separated by a blank line)."},
					"paths":       {"type": "array", "items": {"type": "string"}, "description": "Optional explicit paths to stage. Omit to stage everything."},
					"allow_empty": {"type": "boolean", "default": false}
				},
				"required": ["workspace", "message"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "done",
			Description: "Signal that the work is complete across all workspaces you needed to touch. Exits the loop with status SUCCEEDED.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"summary": {"type": "string"}
				},
				"required": ["summary"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "give_up",
			Description: "Signal that the task cannot be completed. Exits the loop with status GAVE_UP.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"reason": {"type": "string"}
				},
				"required": ["reason"],
				"additionalProperties": false
			}`),
		},
	}
}
