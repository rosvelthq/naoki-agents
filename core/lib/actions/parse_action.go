package actions

import (
	"encoding/json"

	"codara/core/lib/parse"
)

// ParseAction extracts an Action from the model's raw text response.
// Follows the Parse{Type} convention: raw string (possibly with markdown) → *Action.
func ParseAction(response string) (*Action, error) {
	response = parse.ExtractJSON(response)
	var a Action
	if err := json.Unmarshal([]byte(response), &a); err != nil {
		return nil, err
	}
	return &a, nil
}
