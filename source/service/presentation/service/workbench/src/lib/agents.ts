// Mirrors source/service/core/domain/agent/agent.go.
// When more agents are added here, also update that Go file and the seed migration.
export const AGENTS = [
  {
    id: "00000000-0000-4000-8000-00000000a401",
    name: "Naoki Fullstack",
    description: "Fullstack — frontend and backend, or ambiguous scope",
  },
  {
    id: "00000000-0000-4000-8000-00000000a402",
    name: "Naoki Frontend",
    description: "React, TypeScript, Tailwind, shadcn/ui, workbench UI",
  },
  {
    id: "00000000-0000-4000-8000-00000000a403",
    name: "Naoki Backend",
    description: "Go, hexagonal architecture, API, domain, workers",
  },
  {
    id: "00000000-0000-4000-8000-00000000a404",
    name: "Naoki Designer",
    description: "Design systems, tokens, Figma-to-code, visual specs",
  },
  {
    id: "00000000-0000-4000-8000-00000000a405",
    name: "Naoki React Native",
    description: "React Native, Expo, mobile screens, gestures",
  },
  {
    id: "00000000-0000-4000-8000-00000000a406",
    name: "Naoki Swift",
    description: "SwiftUI, UIKit, iOS/macOS native development",
  },
  {
    id: "00000000-0000-4000-8000-00000000a407",
    name: "Naoki Supabase",
    description: "SQL migrations, RLS policies, Auth, Realtime",
  },
  {
    id: "00000000-0000-4000-8000-00000000a408",
    name: "Naoki Bug Solver",
    description: "Root cause analysis, debugging, crash investigation",
  },
  {
    id: "00000000-0000-4000-8000-00000000a409",
    name: "Naoki NPM Solver",
    description: "Dependency resolution, build tool failures, lockfile repair",
  },
] as const;

export type AgentId = (typeof AGENTS)[number]["id"];

export function agentNameById(id: string | null | undefined): string {
  if (!id) {
    return "Unassigned";
  }
  const match = AGENTS.find((a) => a.id === id);
  return match ? match.name : id;
}
