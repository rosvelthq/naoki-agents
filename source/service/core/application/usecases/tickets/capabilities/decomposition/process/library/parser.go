package library

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

type llmDecompositionOutput struct {
	Summary   string         `json:"summary"`
	Reasoning string         `json:"reasoning"`
	Children  []llmChildSpec `json:"children"`
}

type llmChildSpec struct {
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Labels []string `json:"labels,omitempty"`
}

// ParseDecomposition extracts and validates structured output from the LLM response.
func ParseDecomposition(raw string) (Parsed, error) {
	body, err := extractJSONObject(raw)
	if err != nil {
		return Parsed{}, fmt.Errorf("parse decomposition: %w", err)
	}
	var out llmDecompositionOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return Parsed{}, fmt.Errorf("parse decomposition: unmarshal: %w", err)
	}

	if len(out.Children) < MinChildren || len(out.Children) > MaxChildren {
		return Parsed{}, fmt.Errorf("parse decomposition: children count %d outside [%d,%d]",
			len(out.Children), MinChildren, MaxChildren)
	}

	seen := make(map[string]bool, len(out.Children))
	children := make([]ChildTicket, 0, len(out.Children))
	for i, c := range out.Children {
		title := strings.TrimSpace(c.Title)
		if title == "" {
			return Parsed{}, fmt.Errorf("parse decomposition: children[%d].title is empty", i)
		}
		if n := utf8.RuneCountInString(title); n > MaxTitleLength {
			return Parsed{}, fmt.Errorf("parse decomposition: children[%d].title %d chars > max %d",
				i, n, MaxTitleLength)
		}
		// Normalize for the "no duplicates" rule: case- and whitespace-insensitive.
		key := strings.ToLower(strings.Join(strings.Fields(title), " "))
		if seen[key] {
			return Parsed{}, fmt.Errorf("parse decomposition: duplicate child title %q", title)
		}
		seen[key] = true

		childBody := strings.TrimSpace(c.Body)
		if childBody == "" {
			return Parsed{}, fmt.Errorf("parse decomposition: children[%d].body is empty", i)
		}

		if len(c.Labels) > MaxLabelsPerChild {
			return Parsed{}, fmt.Errorf("parse decomposition: children[%d] has %d labels > max %d",
				i, len(c.Labels), MaxLabelsPerChild)
		}
		var labels []string
		for _, l := range c.Labels {
			if l = strings.TrimSpace(l); l != "" {
				labels = append(labels, l)
			}
		}

		children = append(children, ChildTicket{
			Title:  title,
			Body:   childBody,
			Labels: labels,
		})
	}

	return Parsed{
		Children:  children,
		Summary:   strings.TrimSpace(out.Summary),
		Reasoning: strings.TrimSpace(out.Reasoning),
	}, nil
}

func extractJSONObject(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty response")
	}
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return "", fmt.Errorf("no JSON object found")
	}
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			switch c {
			case '\\':
				esc = true
			case '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1], nil
			}
		}
	}
	return "", fmt.Errorf("unterminated JSON object")
}
