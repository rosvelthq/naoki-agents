package core

import (
	"encoding/json"
	"fmt"
)

func DecodeArgs(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func Feedback(format string, args ...any) (Result, error) {
	return Result{Content: fmt.Sprintf(format, args...)}, nil
}
