package hatsu

import "encoding/json"

// decodeStringField extracts a single string field from a JSON object.
// Returns "" on any decode failure or if the field is missing — the
// caller relies on the value only as a comment seed.
func decodeStringField(raw json.RawMessage, key string) string {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}
