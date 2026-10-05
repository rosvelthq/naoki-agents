package conversations

import (
	"encoding/json"
	"strings"
)

// AskToolName is the interactive tool whose call carries a question for the
// user. Its arguments are what a person sees, so they belong in the view.
const AskToolName = "naoki_ask_user"

// ParseAskInteraction builds the view of an ask from its tool call: nil for any
// other tool, for arguments that do not parse, or for an empty question.
// kind is "choice" when asked for and "confirm" otherwise; allow_custom
// defaults to true. The flat-messages migration applies the same rule
// (pg_temp.interaction_of), so old and new rows agree.
func ParseAskInteraction(toolName string, arguments []byte) *Interaction {
	if toolName != AskToolName {
		return nil
	}
	var a struct {
		Question    string   `json:"question"`
		Kind        string   `json:"kind"`
		Options     []string `json:"options"`
		AllowCustom *bool    `json:"allow_custom"`
	}
	if err := json.Unmarshal(arguments, &a); err != nil {
		return nil
	}
	question := strings.TrimSpace(a.Question)
	if question == "" {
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
	options := make([]string, 0, len(a.Options))
	for _, o := range a.Options {
		if s := strings.TrimSpace(o); s != "" {
			options = append(options, s)
		}
	}
	return &Interaction{Kind: kind, Question: question, Options: options, AllowCustom: allow}
}
