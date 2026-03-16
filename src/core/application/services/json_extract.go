package services

import (
	"encoding/json"
	"strings"
)

// extractJSON attempts to find and extract a JSON object from LLM output that
// may be wrapped in markdown code fences or surrounded by prose text.
// It tries multiple strategies in order:
//  1. Direct parse (content is already valid JSON)
//  2. Strip markdown code fences (```json ... ``` or ``` ... ```)
//  3. Find first { ... last } in the content
func extractJSON(content string, dest any) error {
	// Strategy 1: direct unmarshal
	if err := json.Unmarshal([]byte(content), dest); err == nil {
		return nil
	}

	// Strategy 2: strip markdown code fences
	if cleaned := stripCodeFences(content); cleaned != content {
		if err := json.Unmarshal([]byte(cleaned), dest); err == nil {
			return nil
		}
	}

	// Strategy 3: find outermost { ... }
	if extracted := extractBraces(content); extracted != "" {
		if err := json.Unmarshal([]byte(extracted), dest); err == nil {
			return nil
		}
	}

	// All strategies failed — return the original parse error for diagnostics
	return json.Unmarshal([]byte(content), dest)
}

// stripCodeFences removes markdown code fences from content.
// Handles ```json, ```JSON, and plain ``` variants.
func stripCodeFences(content string) string {
	trimmed := strings.TrimSpace(content)

	// Look for opening fence
	fenceIdx := strings.Index(trimmed, "```")
	if fenceIdx == -1 {
		return content
	}

	// Find end of opening fence line
	afterFence := trimmed[fenceIdx+3:]
	newlineIdx := strings.Index(afterFence, "\n")
	if newlineIdx == -1 {
		return content
	}
	body := afterFence[newlineIdx+1:]

	// Find closing fence
	closingIdx := strings.LastIndex(body, "```")
	if closingIdx == -1 {
		return content
	}

	return strings.TrimSpace(body[:closingIdx])
}

// extractBraces finds the first '{' and last '}' and returns the substring.
func extractBraces(content string) string {
	first := strings.Index(content, "{")
	last := strings.LastIndex(content, "}")
	if first == -1 || last == -1 || last <= first {
		return ""
	}
	return content[first : last+1]
}
