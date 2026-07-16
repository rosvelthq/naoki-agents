package library

import (
	"regexp"
	"strings"

	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
)

// mentionPattern captures @agent-name tokens. Names are slug-like: letters,
// digits, and separators (- _ .); the leading character must be alphanumeric.
var mentionPattern = regexp.MustCompile(`(?:^|\s)@([a-zA-Z0-9][a-zA-Z0-9._-]*)`)

// ParseMentions returns the mention candidates in the message, in order,
// normalized to slugs and deduplicated.
func ParseMentions(content string) []string {
	matches := mentionPattern.FindAllStringSubmatch(content, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		slug := Slug(m[1])
		if slug == "" {
			continue
		}
		if _, ok := seen[slug]; ok {
			continue
		}
		seen[slug] = struct{}{}
		out = append(out, slug)
	}
	return out
}

// Slug normalizes an agent name for mention matching: lowercase with any run
// of non-alphanumeric characters collapsed to a single hyphen
// ("Frontend Agent" → "frontend-agent").
func Slug(name string) string {
	var b strings.Builder
	prevHyphen := true // trims leading separators
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlnum {
			b.WriteRune(r)
			prevHyphen = false
			continue
		}
		if !prevHyphen {
			b.WriteByte('-')
			prevHyphen = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// ResolveMentionedAgent resolves the first mention that names an ACTIVE agent
// of the catalog (D-05: the mention resolves which agent runs this turn).
// Returns ErrNoAgentMention when nothing was mentioned,
// ErrMentionedAgentNotFound when no mention matches an active agent, and
// ErrMentionedAgentAmbiguous when a mention matches several agents.
func ResolveMentionedAgent(content string, agents []organization.Agent) (*organization.Agent, error) {
	mentions := ParseMentions(content)
	if len(mentions) == 0 {
		return nil, ticket.ErrNoAgentMention
	}
	bySlug := make(map[string][]*organization.Agent, len(agents))
	for i := range agents {
		if agents[i].Status != organization.AgentStatusActive {
			continue
		}
		slug := Slug(agents[i].Name)
		if slug == "" {
			continue
		}
		bySlug[slug] = append(bySlug[slug], &agents[i])
	}
	for _, mention := range mentions {
		matched := bySlug[mention]
		switch len(matched) {
		case 0:
			continue
		case 1:
			return matched[0], nil
		default:
			return nil, ticket.ErrMentionedAgentAmbiguous
		}
	}
	return nil, ticket.ErrMentionedAgentNotFound
}
