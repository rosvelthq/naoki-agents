package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

// toolFunc runs an allowlisted in-guest tool. "run" / shell is NOT registered here;
// arbitrary commands stay on POST /exec only.
type toolFunc func(args json.RawMessage) (toolResult, error)

type toolResult struct {
	OK      bool   `json:"ok"`
	Content string `json:"content,omitempty"`
	Error   string `json:"error,omitempty"`
}

var tools = map[string]toolFunc{
	"list_dir": runListDir,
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

	res, err := fn(args)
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
