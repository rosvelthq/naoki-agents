package statekeeper

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/memory"
	"naokiagents/services/conversations"
)

// parseState turns the model's answer into a state that fits the event: it
// cuts the JSON object out of any surrounding text, collapses whitespace,
// clips every text to its limit, drops empty and repeated items, and masks
// secrets. It refuses an answer without a summary, and one where something
// sensitive survives the mask.
func parseState(reply string) (conversations.StateView, error) {
	var raw struct {
		Title       string   `json:"title"`
		Summary     string   `json:"summary"`
		Done        []string `json:"done"`
		Pending     []string `json:"pending"`
		Decisions   []string `json:"decisions"`
		TriedFailed []string `json:"triedFailed"`
	}
	if err := json.Unmarshal([]byte(jsonObject(reply)), &raw); err != nil {
		return conversations.StateView{}, fmt.Errorf("%w: reply is not the JSON asked for", errRefused)
	}
	state := conversations.StateView{
		Title:       cleanTitle(raw.Title),
		Summary:     cleanText(raw.Summary, conversations.MaxStateSummaryRunes),
		Done:        cleanList(raw.Done),
		Pending:     cleanList(raw.Pending),
		Decisions:   cleanList(raw.Decisions),
		TriedFailed: cleanList(raw.TriedFailed),
	}
	if state.Summary == "" {
		return conversations.StateView{}, fmt.Errorf("%w: reply has no summary", errRefused)
	}
	if sensitive(state) {
		return conversations.StateView{}, fmt.Errorf("%w: reply still carries something that looks like a secret", errRefused)
	}
	return state, nil
}

// jsonObject cuts the outermost {...} out of a reply, which drops a code fence
// or a sentence around it.
func jsonObject(s string) string {
	start, end := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if start < 0 || end < start {
		return s
	}
	return s[start : end+1]
}

// cleanText masks, flattens and clips one text. Masking comes first, so a
// clip can never leave half a secret behind unmasked.
func cleanText(s string, limit int) string {
	return clip(oneLine(mask(s)), limit)
}

func cleanTitle(s string) string {
	s = strings.Trim(oneLine(mask(s)), "#*\"'` ")
	return clip(s, conversations.MaxStateTitleRunes)
}

func cleanList(items []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, item := range items {
		item = strings.TrimLeft(cleanText(item, conversations.MaxStateItemRunes), "-•* ")
		key := strings.ToLower(item)
		if item == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
		if len(out) == conversations.MaxStateItems {
			break
		}
	}
	return out
}

func sensitive(s conversations.StateView) bool {
	parts := append([]string{s.Title, s.Summary}, s.Done...)
	parts = append(parts, s.Pending...)
	parts = append(parts, s.Decisions...)
	parts = append(parts, s.TriedFailed...)
	for _, p := range parts {
		if memory.Sensitive(p) {
			return true
		}
	}
	return false
}
