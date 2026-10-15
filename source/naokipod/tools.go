package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"naokiagents/naokipod/internal/fstools"
	"naokiagents/services/ecosystem"
)

// toolFunc runs an allowlisted in-guest tool. "run" / shell is NOT registered here;
// arbitrary commands stay on POST /exec only.
type toolFunc func(context.Context, json.RawMessage) (ecosystem.ToolResult, error)

var tools = map[string]toolFunc{
	"list_dir":   func(_ context.Context, args json.RawMessage) (ecosystem.ToolResult, error) { return runListDir(args) },
	"grep":       fsTool(fstools.Grep),
	"find_files": fsTool(fstools.FindFiles),
	"read_file":  fsTool(fstools.ReadFile),
	"write_file": fsTool(fstools.WriteFile),
	"edit_file":  fsTool(fstools.EditFile),
}

func fsTool(fn func(context.Context, json.RawMessage) (string, error)) toolFunc {
	return func(ctx context.Context, args json.RawMessage) (ecosystem.ToolResult, error) {
		content, err := fn(ctx, args)
		if err != nil {
			return ecosystem.ToolResult{OK: false, Error: err.Error()}, nil
		}
		return ecosystem.ToolResult{OK: true, Content: content}, nil
	}
}

func handleTool(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/tools/"), "/")
	if name == "" || strings.Contains(name, "/") {
		http.Error(w, "tool name required", http.StatusBadRequest)
		return
	}
	if name == "run" {
		http.Error(w, "tool not found", http.StatusNotFound)
		return
	}
	fn, ok := tools[name]
	if !ok {
		http.Error(w, "tool not found", http.StatusNotFound)
		return
	}

	var args json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}

	res, err := fn(r.Context(), args)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if !res.OK {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	_ = json.NewEncoder(w).Encode(res)
}
