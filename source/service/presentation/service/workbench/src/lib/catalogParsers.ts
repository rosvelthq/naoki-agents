import type {
  AgentDetail,
  AgentRow,
  DirectiveRel,
  OrgDirectiveRow,
  SkillRow,
} from "@/app/types";

function str(v: unknown): string {
  return typeof v === "string" ? v : "";
}

function strArray(v: unknown): string[] {
  if (!Array.isArray(v)) return [];
  return v.filter((item): item is string => typeof item === "string");
}

export function parseDirectiveRel(json: unknown): DirectiveRel {
  if (!json || typeof json !== "object") {
    return { agents: [], projects: [], repositories: [], globs: [], jobKinds: [] };
  }
  const o = json as Record<string, unknown>;
  return {
    agents: strArray(o.agents),
    projects: strArray(o.projects),
    repositories: strArray(o.repositories),
    globs: strArray(o.globs),
    jobKinds: strArray(o.jobKinds),
  };
}

export function parseAgent(json: unknown): AgentRow | null {
  if (!json || typeof json !== "object") return null;
  const o = json as Record<string, unknown>;
  if (typeof o.id !== "string" || typeof o.name !== "string") return null;
  return {
    id: o.id,
    organizationId: str(o.organizationId),
    name: o.name,
    description: str(o.description),
    status: str(o.status) || "ACTIVE",
    createdAt: str(o.createdAt),
    updatedAt: str(o.updatedAt),
  };
}

export function parseAgents(json: unknown): AgentRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.agents)) return [];
  const out: AgentRow[] = [];
  for (const item of o.agents) {
    const parsed = parseAgent(item);
    if (parsed) out.push(parsed);
  }
  return out;
}

export function parseAgentDetail(json: unknown): AgentDetail | null {
  const base = parseAgent(json);
  if (!base) return null;
  const o = json as Record<string, unknown>;
  return {
    ...base,
    skillIds: strArray(o.skillIds),
  };
}

export function parseSkill(json: unknown): SkillRow | null {
  if (!json || typeof json !== "object") return null;
  const o = json as Record<string, unknown>;
  if (typeof o.id !== "string" || typeof o.name !== "string") return null;
  return {
    id: o.id,
    organizationId: str(o.organizationId),
    name: o.name,
    description: str(o.description),
    content: str(o.content),
    createdAt: str(o.createdAt),
    updatedAt: str(o.updatedAt),
  };
}

export function parseSkills(json: unknown): SkillRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.skills)) return [];
  const out: SkillRow[] = [];
  for (const item of o.skills) {
    const parsed = parseSkill(item);
    if (parsed) out.push(parsed);
  }
  return out;
}

export function parseDirective(json: unknown): OrgDirectiveRow | null {
  if (!json || typeof json !== "object") return null;
  const o = json as Record<string, unknown>;
  if (typeof o.id !== "string" || typeof o.name !== "string") return null;
  return {
    id: o.id,
    organizationId: str(o.organizationId),
    kind: str(o.kind),
    name: o.name,
    description: str(o.description),
    content: str(o.content),
    rel: parseDirectiveRel(o.rel),
    createdAt: str(o.createdAt),
    updatedAt: str(o.updatedAt),
  };
}

export function parseDirectives(json: unknown): OrgDirectiveRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.directives)) return [];
  const out: OrgDirectiveRow[] = [];
  for (const item of o.directives) {
    const parsed = parseDirective(item);
    if (parsed) out.push(parsed);
  }
  return out;
}
