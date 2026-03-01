package tools

import (
	"encoding/json"
	"fmt"

	"codara/core/lib/parse"
)

// ParseCall extracts a Call from the model's raw text response.
// Follows the Parse{Type} convention: raw string (possibly with markdown) → *Call.
func ParseCall(raw string) (*Call, error) {
	raw = parse.ExtractJSON(raw)
	var c Call
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w — model response was: %.200s", err, raw)
	}
	if c.Tool == "" {
		return nil, fmt.Errorf("missing \"tool\" key in JSON")
	}
	if c.Params == nil {
		c.Params = make(map[string]interface{})
	}
	return &c, nil
}
