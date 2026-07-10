package library

import "strings"

// Mode selects the chat's tool surface and behaviour for one send.
type Mode string

const (
	// ModeAgent is the default: read + write tools, web search, and planning.
	ModeAgent Mode = "agent"
	// ModeAsk is read-only: no mutations. Workspace Q&A with web search
	// available for current or external information.
	ModeAsk Mode = "ask"
	// ModeWeb focuses on web research plus read tools; no mutations.
	ModeWeb Mode = "web"
	// ModePlan exposes the planning tools (backlog, stories, routes) plus reads.
	ModePlan Mode = "plan"
	// ModeSimple is the guided "Lovable-style" mode: one clarifying question,
	// fixed Supabase stack, extended design style picker, one fat ticket.
	ModeSimple Mode = "simple"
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
	case ModeSimple:
		return ModeSimple
	default:
		return ModeAgent
	}
}

// AllowsWrites reports whether the mode may mutate workspace data.
func (m Mode) AllowsWrites() bool { return m == ModeAgent }

// AllowsWebSearch reports whether the mode exposes the web search tool.
// All assistant chat modes may search the web when the provider is configured.
func (m Mode) AllowsWebSearch() bool { return true }

// AllowsPlanning reports whether the mode exposes the planning tools.
func (m Mode) AllowsPlanning() bool { return m == ModeAgent || m == ModePlan }

// AllowsSimple reports whether the mode is the guided Simple (Lovable-style) mode.
func (m Mode) AllowsSimple() bool { return m == ModeSimple }
