// Package agent holds well-known identifiers for built-in agents. Only one
// agent exists in v1 ("Naoki Fullstack"); the ID is deterministic so the
// workable-ticket rule in plan 02 can compare against it without a lookup.
package agent

// FullstackAgentID is the deterministic UUID of the built-in "Naoki Fullstack"
// agent. The seed script (plan 01) inserts the row; plan 02's workable rule
// filters tickets by assigned_agent_id == FullstackAgentID.
const FullstackAgentID = "00000000-0000-4000-8000-00000000a401"

// FullstackAgentName is the display name stored in agents.name.
const FullstackAgentName = "Naoki Fullstack"
