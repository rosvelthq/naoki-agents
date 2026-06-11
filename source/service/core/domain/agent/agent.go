// Package agent holds well-known identifiers for built-in agents.
// Each agent specialises in a domain; the orchestrator routes tickets to
// the appropriate one based on title/description analysis.
package agent

// Built-in agent UUIDs. IDs are deterministic so the workable-ticket rule
// can compare against them without a DB lookup. The seed migration inserts
// all rows with ON CONFLICT DO NOTHING so re-runs are safe.
const (
	FullstackAgentID = "00000000-0000-4000-8000-00000000a401"
	FrontendAgentID  = "00000000-0000-4000-8000-00000000a402"
	BackendAgentID   = "00000000-0000-4000-8000-00000000a403"
	DesignerAgentID  = "00000000-0000-4000-8000-00000000a404"
	ReactNativeAgentID = "00000000-0000-4000-8000-00000000a405"
	SwiftAgentID     = "00000000-0000-4000-8000-00000000a406"
	SupabaseAgentID  = "00000000-0000-4000-8000-00000000a407"
	BugSolverAgentID = "00000000-0000-4000-8000-00000000a408"
	NPMSolverAgentID = "00000000-0000-4000-8000-00000000a409"
)

// Built-in agent display names stored in tkt_agents.name.
const (
	FullstackAgentName   = "Naoki Fullstack"
	FrontendAgentName    = "Naoki Frontend"
	BackendAgentName     = "Naoki Backend"
	DesignerAgentName    = "Naoki Designer"
	ReactNativeAgentName = "Naoki React Native"
	SwiftAgentName       = "Naoki Swift"
	SupabaseAgentName    = "Naoki Supabase"
	BugSolverAgentName   = "Naoki Bug Solver"
	NPMSolverAgentName   = "Naoki NPM Solver"
)

// builtinIDs is the complete set of deterministic agent UUIDs shipped with
// naoki-agents. Keeping this as a map gives O(1) lookup for IsBuiltin.
var builtinIDs = map[string]struct{}{
	FullstackAgentID:   {},
	FrontendAgentID:    {},
	BackendAgentID:     {},
	DesignerAgentID:    {},
	ReactNativeAgentID: {},
	SwiftAgentID:       {},
	SupabaseAgentID:    {},
	BugSolverAgentID:   {},
	NPMSolverAgentID:   {},
}

// IsBuiltin reports whether id belongs to one of the built-in Naoki agents.
// A nil pointer returns false.
func IsBuiltin(id *string) bool {
	if id == nil {
		return false
	}
	_, ok := builtinIDs[*id]
	return ok
}
