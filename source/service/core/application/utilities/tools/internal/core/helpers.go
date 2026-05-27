package core

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

const MaxHumanLen = 120

func TruncateHuman(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		max = MaxHumanLen
	}
	if len(s) <= max {
		return s
	}
	const ell = "…"
	if max <= len(ell) {
		return ell[:max]
	}
	return s[:max-len(ell)] + ell
}

func PathBasename(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	if base == "." || base == "/" {
		return TruncateHuman(path, MaxHumanLen)
	}
	return TruncateHuman(base, MaxHumanLen)
}

func DecodeArgs(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func Feedback(format string, args ...any) (Result, error) {
	return Result{Content: fmt.Sprintf(format, args...)}, nil
}
