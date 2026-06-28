package library

import "strings"

// Mode selects the chat's tool surface and behaviour for one send.
type Mode string

const (
	// ModeAgent is the default: read + write tools, web search, and planning.
	ModeAgent Mode = "agent"
	// ModeAsk is read-only: no mutations, no web search. Workspace Q&A.
	ModeAsk Mode = "ask"
	// ModeWeb adds web search to the read tools; no mutations.
	ModeWeb Mode = "web"
	// ModePlan exposes the planning tools (backlog, stories, routes) plus reads.
	ModePlan Mode = "plan"
)

// ParseMode normalizes a client-supplied mode, defaulting to ModeAgent.
func ParseMode(s string) Mode {
	switch Mode(strings.ToLower(strings.TrimSpace(s))) {
	case ModeAsk:
		return ModeAsk
	case ModeWeb:
		return ModeWeb
	case ModePlan:
		return ModePlan
	default:
		return ModeAgent
	}
}

// AllowsWrites reports whether the mode may mutate workspace data.
func (m Mode) AllowsWrites() bool { return m == ModeAgent }

// AllowsWebSearch reports whether the mode exposes the web search tool.
func (m Mode) AllowsWebSearch() bool { return m == ModeAgent || m == ModeWeb }

// AllowsPlanning reports whether the mode exposes the planning tools.
func (m Mode) AllowsPlanning() bool { return m == ModeAgent || m == ModePlan }
