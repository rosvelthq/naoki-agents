package askuser

import (
	"encoding/json"
	"strings"
)

const ToolName = "naoki_ask_user"

// Interaction is the public subset of naoki_ask_user arguments (no secrets).
type Interaction struct {
	Kind        string // confirm | choice
	Question    string
	Options     []string
	AllowCustom bool
}

// ParseInteraction extracts UI controls from stored tool-call arguments.
func ParseInteraction(toolName, arguments string) *Interaction {
	if toolName != ToolName {
		return nil
	}
	var a struct {
		Question    string   `json:"question"`
		Kind        string   `json:"kind"`
		Options     []string `json:"options"`
		AllowCustom *bool    `json:"allow_custom"`
	}
	if err := json.Unmarshal([]byte(arguments), &a); err != nil {
		return nil
	}
	q := strings.TrimSpace(a.Question)
	if q == "" {
		return nil
	}
	kind := "confirm"
	if a.Kind == "choice" {
		kind = "choice"
	}
	allow := true
	if a.AllowCustom != nil {
		allow = *a.AllowCustom
	}
	opts := make([]string, 0, len(a.Options))
	for _, o := range a.Options {
		if s := strings.TrimSpace(o); s != "" {
			opts = append(opts, s)
		}
	}
	return &Interaction{
		Kind:        kind,
		Question:    q,
		Options:     opts,
		AllowCustom: allow,
	}
}
