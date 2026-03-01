package actions

// Action represents a single tool call from the model (deprecated: use tools.Call and tools.ParseCall).
type Action struct {
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	Content string `json:"content,omitempty"`
	Command string `json:"command,omitempty"`
	Done    bool   `json:"done,omitempty"`
}
