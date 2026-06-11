package library

import (
	"regexp"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

const textualReferenceConfidence = 0.75

var (
	uuidRE  = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	nkRefRE = regexp.MustCompile(`(?i)\bNK-(\d+)\b`)
	hashRE  = regexp.MustCompile(`(?i)#(\d+)\b`)
)

// TextualMatch is a peer ticket referenced in free text.
type TextualMatch struct {
	PeerTicketID string
	Confidence   float64
	Reason       string
}

// DetectTextualReferences resolves ticket mentions in text against project peers.
//
// Deprecated: UUID/NK-/#n/name-substring heuristics only; brittle for rename and
// implicit deps. IP-438 adds LLM inference with rationale.
func DetectTextualReferences(text string, selfID string, peers []ticket.Ticket) []TextualMatch {
	text = strings.TrimSpace(text)
	if text == "" || len(peers) == 0 {
		return nil
	}
	byID := indexPeers(peers)
	var out []TextualMatch
	seen := map[string]struct{}{}

	add := func(id, reason string) {
		if id == "" || id == selfID {
			return
		}
		if _, ok := byID[id]; !ok {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		out = append(out, TextualMatch{
			PeerTicketID: id,
			Confidence:   textualReferenceConfidence,
			Reason:       reason,
		})
	}

	for _, id := range uuidRE.FindAllString(text, -1) {
		add(strings.ToLower(id), "uuid reference")
	}
	for _, m := range nkRefRE.FindAllStringSubmatch(text, -1) {
		if peer := matchNKRef(m[1], peers); peer != "" {
			add(peer, "NK-"+m[1]+" reference")
		}
	}
	for _, m := range hashRE.FindAllStringSubmatch(text, -1) {
		if peer := matchHashRef(m[1], peers); peer != "" {
			add(peer, "#"+m[1]+" reference")
		}
	}
	lower := strings.ToLower(text)
	for _, p := range peers {
		if p.ID == selfID {
			continue
		}
		name := strings.TrimSpace(p.Name)
		if len(name) < 3 {
			continue
		}
		if strings.Contains(lower, strings.ToLower(name)) {
			add(p.ID, "name reference")
		}
	}
	return out
}

func indexPeers(peers []ticket.Ticket) map[string]ticket.Ticket {
	out := make(map[string]ticket.Ticket, len(peers))
	for _, p := range peers {
		out[p.ID] = p
	}
	return out
}

func matchNKRef(num string, peers []ticket.Ticket) string {
	target := "nk-" + num
	for _, p := range peers {
		if strings.EqualFold(p.Name, target) || strings.Contains(strings.ToLower(p.Name), target) {
			return p.ID
		}
	}
	return ""
}

func matchHashRef(num string, peers []ticket.Ticket) string {
	for _, p := range peers {
		if strings.HasSuffix(p.Name, num) || strings.Contains(p.Name, "#"+num) {
			return p.ID
		}
	}
	return ""
}
