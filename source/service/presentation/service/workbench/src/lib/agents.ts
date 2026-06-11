import type { AgentRow } from "@/app/types";

export function agentNameById(
  id: string | null | undefined,
  agents: readonly AgentRow[],
): string {
  if (!id) {
    return "Unassigned";
  }
  const match = agents.find((a) => a.id === id);
  return match ? match.name : id;
}
