// Package agent holds well-known display names for built-in agents.
package agent

// FullstackAgentID is a deterministic UUID used by demo/workbench seeds that
// insert a fixed org_agents row. Runtime org create provisions a random UUID;
// workable tickets match any ACTIVE assigned org agent (D-20).
const FullstackAgentID = "00000000-0000-4000-8000-00000000a401"

// FullstackAgentName is the display name for the default fullstack agent seeded on org create.
const FullstackAgentName = "Naoki Fullstack"
