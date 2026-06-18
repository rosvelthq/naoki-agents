package library

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

type llmEvaluationOutput struct {
	Tickets []llmTicketEval `json:"tickets"`
}

type llmTicketEval struct {
	TicketID   string `json:"ticket_id"`
	Effort     string `json:"effort"`
	Verdict    string `json:"verdict"`
	Confidence int    `json:"confidence"`
	Summary    string `json:"summary"`
	Reasoning  string `json:"reasoning,omitempty"`
}

// ParseEvaluation extracts and validates the structured payload from the
// LLM's free-form response. Accepts either a bare JSON object or a
// fenced ```json``` block; anything outside the first balanced object is
// ignored, which handles models that prepend a courtesy "Sure, here is…".
//
// expected is the set of ticket IDs the worker wants back; the parser
// errors if the model invented IDs or missed any.
func ParseEvaluation(raw string, expected []string) ([]TicketEvaluation, error) {
	body, err := extractJSONObject(raw)
	if err != nil {
		return nil, fmt.Errorf("parse evaluation: %w", err)
	}
	var out llmEvaluationOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return nil, fmt.Errorf("parse evaluation: unmarshal: %w", err)
	}
	if len(out.Tickets) == 0 {
		return nil, fmt.Errorf("parse evaluation: tickets array is empty")
	}

	expectedSet := make(map[string]bool, len(expected))
	for _, id := range expected {
		expectedSet[id] = true
	}
	seen := make(map[string]bool, len(out.Tickets))

	res := make([]TicketEvaluation, 0, len(out.Tickets))
	for i, t := range out.Tickets {
		if t.TicketID == "" {
			return nil, fmt.Errorf("parse evaluation: tickets[%d].ticket_id is empty", i)
		}
		if !expectedSet[t.TicketID] {
			return nil, fmt.Errorf("parse evaluation: tickets[%d] has unexpected id %q", i, t.TicketID)
		}
		if seen[t.TicketID] {
			return nil, fmt.Errorf("parse evaluation: duplicate ticket id %q", t.TicketID)
		}
		seen[t.TicketID] = true
		effort, err := ticket.ParseEffort(t.Effort)
		if err != nil {
			return nil, fmt.Errorf("parse evaluation: tickets[%d]: %w", i, err)
		}
		verdict, err := parseLLMVerdict(t.Verdict)
		if err != nil {
			return nil, fmt.Errorf("parse evaluation: tickets[%d]: %w", i, err)
		}
		if t.Confidence < 0 || t.Confidence > 100 {
			return nil, fmt.Errorf("parse evaluation: tickets[%d].confidence %d out of [0,100]", i, t.Confidence)
		}
		if strings.TrimSpace(t.Summary) == "" {
			return nil, fmt.Errorf("parse evaluation: tickets[%d].summary is empty", i)
		}
		res = append(res, TicketEvaluation{
			TicketID:   t.TicketID,
			Effort:     effort,
			Verdict:    verdict,
			Confidence: t.Confidence,
			Summary:    strings.TrimSpace(t.Summary),
			Reasoning:  strings.TrimSpace(t.Reasoning),
		})
	}
	for _, id := range expected {
		if !seen[id] {
			return nil, fmt.Errorf("parse evaluation: missing ticket id %q in response", id)
		}
	}
	return res, nil
}

// parseLLMVerdict validates verdict values from submit_evaluation payloads.
// Legacy aliases (MEDIUM_OR_LOWER, COMPLEX) are rejected here — use
// [ticket.ParseEvaluationVerdict] when reading historical events/rows.
func parseLLMVerdict(s string) (ticket.EvaluationVerdict, error) {
	v := ticket.EvaluationVerdict(s)
	switch v {
	case ticket.VerdictExecute, ticket.VerdictDecompose, ticket.VerdictAmbiguous, ticket.VerdictUnworkable:
		return v, nil
	default:
		return "", fmt.Errorf("invalid evaluation verdict: %q", s)
	}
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
