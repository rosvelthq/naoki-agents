package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// PStr returns a string param from the map, or "" if missing.
func PStr(p map[string]interface{}, key string) string {
	if v, ok := p[key]; ok && v != nil {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

// PInt returns an integer param, or def if missing/invalid.
func PInt(p map[string]interface{}, key string, def int) int {
	v, ok := p[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		if i, err := strconv.Atoi(n); err == nil {
			return i
		}
	}
	return def
}

// PBool returns a boolean param, or false if missing/invalid.
func PBool(p map[string]interface{}, key string) bool {
	v, ok := p[key]
	if !ok || v == nil {
		return false
	}
	return pBoolVal(v)
}

func pBoolVal(v interface{}) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return strings.EqualFold(b, "true")
	case float64:
		return b != 0
	}
	return false
}

// Ok returns a successful ToolResult.
func Ok(tool, format string, a ...interface{}) ToolResult {
	return ToolResult{Tool: tool, Success: true, Output: fmt.Sprintf(format, a...)}
}

// Fail returns a failed ToolResult.
func Fail(tool, format string, a ...interface{}) ToolResult {
	return ToolResult{Tool: tool, Success: false, Output: fmt.Sprintf(format, a...)}
}
