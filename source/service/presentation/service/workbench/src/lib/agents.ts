// Mirrors source/service/core/domain/agent/agent.go. v1 ships with a single
// built-in agent; when more are added this should become a GET /v1/agents fetch.
export const AGENTS = [
  { id: "00000000-0000-4000-8000-00000000a401", name: "Naoki Fullstack" },
] as const;

export function agentNameById(id: string | null | undefined): string {
  if (!id) {
    return "Unassigned";
  }
  const match = AGENTS.find((a) => a.id === id);
  return match ? match.name : id;
}
