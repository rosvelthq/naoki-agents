import type { ChatSseFrame } from "@/lib/chatSse";

// Rich cards rendered from a tool result. The backend tools return a small JSON
// payload as their `preview` content tagged with a `card` discriminator; this
// parses that payload off a `tool_call_finished` frame. Tools that return plain
// text simply don't match and fall back to the normal tool-call chip.

export type RepoOption = {
  fullName: string;
  repoId: number;
  private: boolean;
};

// Plan canvas model. The shapes mirror the JSON the backend tool emits and the
// payload POST /v1/projects/from-backlog accepts, so the edited canvas can be
// sent straight back to create the project.
export type PlanTask = {
  id: string;
  title: string;
  tech: string;
  priority: string;
  estimateTickets: number;
};
export type PlanSection = {
  id: string;
  title: string;
  icon: string;
  children: PlanTask[];
};
export type PlanStory = { id: string; title: string; description: string };
export type PlanStorySection = { id: string; title: string; children: PlanStory[] };
export type PlanRoute = { id: string; title: string };
export type PlanRouteSection = { id: string; title: string; children: PlanRoute[] };
export type PlanClarification = { question: string; answer: string };
export type PlanRepository = {
  name: string;
  role: string;
  description: string;
  productType: string;
  templateHint: string;
};

export type PlanBacklogCard = {
  kind: "plan_backlog";
  name: string;
  description: string;
  productType: string;
  sections: PlanSection[];
  stories: PlanStorySection[];
  routes: PlanRouteSection[];
  clarifications: PlanClarification[];
  repositories: PlanRepository[];
};

// Redirect card: the assistant created a one-shot interactive session and the UI
// should navigate the user straight into it.
export type SessionRedirectCard = {
  kind: "session_redirect";
  projectId: string;
  trackerId: string;
  ticketId: string;
  name: string;
};

// Integration setup card: the assistant researched a third-party integration and
// proposes the environment variables it needs, so the user can save them to the
// project (or, when in a task context, only to that task for testing).
export type IntegrationVariable = { name: string; description: string; required: boolean };
export type IntegrationSetupCard = {
  kind: "integration_setup";
  name: string;
  docsUrl: string;
  variables: IntegrationVariable[];
};

export type ChatCard =
  | { kind: "github_connect"; url: string; label: string }
  | { kind: "mcp_connect"; url: string; label: string; authorizationServer: string }
  | { kind: "github_repos"; installationId: string; repos: RepoOption[] }
  | {
      kind: "project_preview";
      projectId: string;
      name: string;
      tracker: string;
      repoFullName: string;
    }
  | SessionRedirectCard
  | IntegrationSetupCard
  | PlanBacklogCard;

function record(v: unknown): Record<string, unknown> | null {
  if (!v || typeof v !== "object" || Array.isArray(v)) {
    return null;
  }
  return v as Record<string, unknown>;
}

function str(v: unknown): string {
  return typeof v === "string" ? v : "";
}

function num(v: unknown): number {
  return typeof v === "number" && Number.isFinite(v) ? v : 0;
}

function parsePlanSections(v: unknown): PlanSection[] {
  if (!Array.isArray(v)) {
    return [];
  }
  const out: PlanSection[] = [];
  for (const item of v) {
    const o = record(item);
    if (!o) {
      continue;
    }
    const children: PlanTask[] = [];
    if (Array.isArray(o.children)) {
      for (const c of o.children) {
        const t = record(c);
        if (!t) {
          continue;
        }
        children.push({
          id: str(t.id),
          title: str(t.title),
          tech: str(t.tech),
          priority: str(t.priority),
          estimateTickets: num(t.estimate_tickets),
        });
      }
    }
    out.push({ id: str(o.id), title: str(o.title), icon: str(o.icon), children });
  }
  return out;
}

function parsePlanStories(v: unknown): PlanStorySection[] {
  if (!Array.isArray(v)) {
    return [];
  }
  const out: PlanStorySection[] = [];
  for (const item of v) {
    const o = record(item);
    if (!o) {
      continue;
    }
    const children: PlanStory[] = [];
    if (Array.isArray(o.children)) {
      for (const c of o.children) {
        const s = record(c);
        if (!s) {
          continue;
        }
        children.push({ id: str(s.id), title: str(s.title), description: str(s.description) });
      }
    }
    out.push({ id: str(o.id), title: str(o.title), children });
  }
  return out;
}

function parsePlanRoutes(v: unknown): PlanRouteSection[] {
  if (!Array.isArray(v)) {
    return [];
  }
  const out: PlanRouteSection[] = [];
  for (const item of v) {
    const o = record(item);
    if (!o) {
      continue;
    }
    const children: PlanRoute[] = [];
    if (Array.isArray(o.children)) {
      for (const c of o.children) {
        const r = record(c);
        if (!r) {
          continue;
        }
        children.push({ id: str(r.id), title: str(r.title) });
      }
    }
    out.push({ id: str(o.id), title: str(o.title), children });
  }
  return out;
}

function parsePlanClarifications(v: unknown): PlanClarification[] {
  if (!Array.isArray(v)) {
    return [];
  }
  const out: PlanClarification[] = [];
  for (const item of v) {
    const o = record(item);
    if (!o) {
      continue;
    }
    const question = str(o.question);
    const answer = str(o.answer);
    if (question === "" || answer === "") {
      continue;
    }
    out.push({ question, answer });
  }
  return out;
}

function parsePlanRepositories(v: unknown): PlanRepository[] {
  if (!Array.isArray(v)) {
    return [];
  }
  const out: PlanRepository[] = [];
  for (const item of v) {
    const o = record(item);
    if (!o) {
      continue;
    }
    const name = str(o.name);
    if (name === "") {
      continue;
    }
    out.push({
      name,
      role: str(o.role),
      description: str(o.description),
      productType: str(o.product_type),
      templateHint: str(o.template_hint),
    });
  }
  return out;
}

function parseRepos(v: unknown): RepoOption[] {
  if (!Array.isArray(v)) {
    return [];
  }
  const out: RepoOption[] = [];
  for (const item of v) {
    const o = record(item);
    if (!o) {
      continue;
    }
    const fullName = str(o.full_name);
    const repoId = typeof o.repo_id === "number" ? o.repo_id : 0;
    if (fullName === "" || repoId === 0) {
      continue;
    }
    out.push({ fullName, repoId, private: o.private === true });
  }
  return out;
}

function parseIntegrationVariables(v: unknown): IntegrationVariable[] {
  if (!Array.isArray(v)) {
    return [];
  }
  const out: IntegrationVariable[] = [];
  for (const item of v) {
    const o = record(item);
    if (!o) {
      continue;
    }
    const name = str(o.name);
    if (name === "") {
      continue;
    }
    out.push({
      name,
      description: str(o.description),
      required: o.required !== false,
    });
  }
  return out;
}

function toCard(payload: Record<string, unknown>): ChatCard | null {
  switch (payload.card) {
    case "github_connect": {
      const url = str(payload.url);
      if (url === "") {
        return null;
      }
      return { kind: "github_connect", url, label: str(payload.label) || "Connect GitHub" };
    }
    case "mcp_connect": {
      const url = str(payload.url);
      if (url === "") {
        return null;
      }
      return {
        kind: "mcp_connect",
        url,
        label: str(payload.label) || "Connect",
        authorizationServer: str(payload.authorization_server),
      };
    }
    case "github_repos": {
      const repos = parseRepos(payload.repos);
      const installationId = str(payload.installation_id);
      if (repos.length === 0 || installationId === "") {
        return null;
      }
      return { kind: "github_repos", installationId, repos };
    }
    case "project_preview": {
      const projectId = str(payload.project_id);
      if (projectId === "") {
        return null;
      }
      return {
        kind: "project_preview",
        projectId,
        name: str(payload.name),
        tracker: str(payload.tracker),
        repoFullName: str(payload.repo_full_name),
      };
    }
    case "session_redirect": {
      const projectId = str(payload.project_id);
      const trackerId = str(payload.tracker_id);
      const ticketId = str(payload.ticket_id);
      if (projectId === "" || trackerId === "" || ticketId === "") {
        return null;
      }
      return { kind: "session_redirect", projectId, trackerId, ticketId, name: str(payload.name) };
    }
    case "integration_setup": {
      const name = str(payload.name);
      const variables = parseIntegrationVariables(payload.variables);
      if (name === "" || variables.length === 0) {
        return null;
      }
      return { kind: "integration_setup", name, docsUrl: str(payload.docs_url), variables };
    }
    case "plan_backlog": {
      const sections = parsePlanSections(payload.sections);
      const stories = parsePlanStories(payload.stories);
      const routes = parsePlanRoutes(payload.routes);
      if (sections.length === 0 && stories.length === 0 && routes.length === 0) {
        return null;
      }
      return {
        kind: "plan_backlog",
        name: str(payload.name),
        description: str(payload.description),
        productType: str(payload.product_type),
        sections,
        stories,
        routes,
        clarifications: parsePlanClarifications(payload.clarifications),
        repositories: parsePlanRepositories(payload.repositories),
      };
    }
    default:
      return null;
  }
}

/**
 * parseChatCardFrame returns a rich card when a `tool_call_finished` frame
 * carries a recognized JSON payload, otherwise null.
 */
export function parseChatCardFrame(frame: ChatSseFrame): ChatCard | null {
  if (frame.event !== "tool_call_finished") {
    return null;
  }
  const o = record(frame.data);
  if (!o || o.status === "error" || typeof o.preview !== "string") {
    return null;
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(o.preview) as unknown;
  } catch {
    return null;
  }
  const payload = record(parsed);
  if (!payload) {
    return null;
  }
  return toCard(payload);
}

/** Request body for POST /v1/projects/from-backlog, built from an edited plan. */
export type CreateProjectFromBacklogBody = {
  name: string;
  description: string;
  product_type: string;
  backlog: {
    product_type: string;
    sections: Array<{
      id: string;
      title: string;
      icon: string;
      children: Array<{
        id: string;
        title: string;
        tech: string;
        priority: string;
        estimate_tickets: number;
      }>;
    }>;
    stories: Array<{
      id: string;
      title: string;
      children: Array<{ id: string; title: string; description: string }>;
    }>;
    routes: Array<{
      id: string;
      title: string;
      children: Array<{ id: string; title: string }>;
    }>;
  };
  clarifications: Array<{ question: string; answer: string }>;
  repositories: Array<{
    name: string;
    role: string;
    description: string;
    product_type: string;
    template_hint: string;
  }>;
};

/**
 * planBacklogRequestBody converts an edited plan canvas back into the snake_case
 * payload POST /v1/projects/from-backlog accepts.
 */
export function planBacklogRequestBody(card: PlanBacklogCard): CreateProjectFromBacklogBody {
  return {
    name: card.name,
    description: card.description,
    product_type: card.productType,
    backlog: {
      product_type: card.productType,
      sections: card.sections.map((s) => ({
        id: s.id,
        title: s.title,
        icon: s.icon,
        children: s.children.map((t) => ({
          id: t.id,
          title: t.title,
          tech: t.tech,
          priority: t.priority,
          estimate_tickets: t.estimateTickets,
        })),
      })),
      stories: card.stories.map((s) => ({
        id: s.id,
        title: s.title,
        children: s.children.map((i) => ({
          id: i.id,
          title: i.title,
          description: i.description,
        })),
      })),
      routes: card.routes.map((s) => ({
        id: s.id,
        title: s.title,
        children: s.children.map((i) => ({ id: i.id, title: i.title })),
      })),
    },
    clarifications: card.clarifications.map((c) => ({
      question: c.question,
      answer: c.answer,
    })),
    repositories: card.repositories.map((repo) => ({
      name: repo.name,
      role: repo.role,
      description: repo.description,
      product_type: repo.productType,
      template_hint: repo.templateHint,
    })),
  };
}
