package platform

import (
	"encoding/json"
	"fmt"
)

// parseArgs deserializes JSON args into a typed struct.
func parseArgs[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("parsing tool arguments: %w", err)
	}
	return v, nil
}
