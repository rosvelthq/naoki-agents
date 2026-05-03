package process

import (
	"encoding/json"
	"fmt"
	"strings"
)

// llmDecompositionOutput is the JSON shape the LLM is asked to emit.
// Kept tiny so the prompt can show the schema verbatim.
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

// parseDecomposition extracts and validates the structured payload from
// the LLM's free-form response. Tolerates fenced ```json``` blocks and
// leading prose — same shape as parseEvaluation in the sibling package.
//
// Out-of-range child counts, duplicate titles, oversize titles, and
// empty bodies are all returned as errors. Callers should treat any
// error from this function as non-crash-class (validation failure of
// model output, not infrastructure failure).
func parseDecomposition(raw string) (Result, error) {
	body, err := extractJSONObject(raw)
	if err != nil {
		return Result{}, fmt.Errorf("parse decomposition: %w", err)
	}
	var out llmDecompositionOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return Result{}, fmt.Errorf("parse decomposition: unmarshal: %w", err)
	}

	if len(out.Children) < MinChildren || len(out.Children) > MaxChildren {
		return Result{}, fmt.Errorf("parse decomposition: children count %d outside [%d,%d]",
			len(out.Children), MinChildren, MaxChildren)
	}

	seen := make(map[string]bool, len(out.Children))
	children := make([]ChildTicket, 0, len(out.Children))
	for i, c := range out.Children {
		title := strings.TrimSpace(c.Title)
		if title == "" {
			return Result{}, fmt.Errorf("parse decomposition: children[%d].title is empty", i)
		}
		if len(title) > MaxTitleLength {
			return Result{}, fmt.Errorf("parse decomposition: children[%d].title %d chars > max %d",
				i, len(title), MaxTitleLength)
		}
		if seen[title] {
			return Result{}, fmt.Errorf("parse decomposition: duplicate child title %q", title)
		}
		seen[title] = true

		body := strings.TrimSpace(c.Body)
		if body == "" {
			return Result{}, fmt.Errorf("parse decomposition: children[%d].body is empty", i)
		}

		if len(c.Labels) > MaxLabelsPerChild {
			return Result{}, fmt.Errorf("parse decomposition: children[%d] has %d labels > max %d",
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
			Body:   body,
			Labels: labels,
		})
	}

	return Result{
		Children:  children,
		Summary:   strings.TrimSpace(out.Summary),
		Reasoning: strings.TrimSpace(out.Reasoning),
	}, nil
}

// extractJSONObject returns the first top-level {...} block in s.
// Tolerates surrounding prose and a single ```json fence. Mirrors the
// helper in evaluation/process — duplicated rather than shared so the
// two parsers stay independently swappable.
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
