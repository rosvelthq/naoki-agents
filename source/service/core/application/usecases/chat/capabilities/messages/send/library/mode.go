package library

import "strings"

// Mode selects the chat's *flow*, not its tool surface. All three modes share
// the exact same tools; the mode only changes how the assistant reaches the
// objective. There is no read-only mode — capability differences are enforced
// by the tools themselves and by the deterministic per-mode prompt, never by
// hiding tools per mode.
type Mode string

const (
	// ModeFlexible is the default: the assistant does what the user asks with
	// minimal questions. Loosest flow.
	ModeFlexible Mode = "flexible"
	// ModePlan is strict-plan: run the clarifying interview, then ALWAYS create
	// the full package (project + template repo + expert agent + skills +
	// ticket) via naoki_create_project_from_plan. It never stops at a plan.
	ModePlan Mode = "plan"
	// ModeBuild is strict-build: same deterministic outcome as plan but with no
	// interview — synthesize clarifications from the request and go straight to
	// naoki_create_project_from_plan.
	ModeBuild Mode = "build"
)

// ParseMode normalizes a client-supplied mode, defaulting to ModeFlexible.
// Legacy mode values (agent, ask, web, simple) are intentionally gone; anything
// unrecognized collapses to flexible.
func ParseMode(s string) Mode {
	switch Mode(strings.ToLower(strings.TrimSpace(s))) {
	case ModeBuild:
		return ModeBuild
	case ModePlan:
		return ModePlan
	default:
		return ModeFlexible
	}
}

// Strict reports whether the mode has a fixed, deterministic outcome (build and
// plan both always end in the full create_project_from_plan package).
func (m Mode) Strict() bool { return m == ModeBuild || m == ModePlan }
