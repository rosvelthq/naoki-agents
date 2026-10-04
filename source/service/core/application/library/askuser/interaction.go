package askuser

import (
	"naokiagents/services/conversations"
)

const ToolName = conversations.AskToolName

// Interaction is the public subset of naoki_ask_user arguments (no secrets).
type Interaction struct {
	Kind        string // confirm | choice
	Question    string
	Options     []string
	AllowCustom bool
}

// ParseInteraction extracts UI controls from stored tool-call arguments. The
// rule lives in the conversations contract, which also writes it into each
// ask's view; this keeps the shape callers here already use.
func ParseInteraction(toolName, arguments string) *Interaction {
	v := conversations.ParseAskInteraction(toolName, []byte(arguments))
	if v == nil {
		return nil
	}
	return &Interaction{Kind: v.Kind, Question: v.Question, Options: v.Options, AllowCustom: v.AllowCustom}
}
