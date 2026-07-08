// Types + parsers for the per-project MCP servers API (PR 4 workbench UI).
// Mirrors the DTOs in adapters/httpapi/platform/handlers/projectruntime.

/** Computed status returned by the API (never persisted server-side). */
export type McpServerStatus =
  | "connected"
  | "needs_authorization"
  | "needs_attention"
  | "static"
  | string;

export type McpServerRow = {
  name: string;
  url: string;
  description: string;
  enabled: boolean;
  isOrgScoped: boolean;
  isAllProjects: boolean;
  headers: Record<string, string>;
  projectIds: string[];
  status: McpServerStatus;
};

export type McpTool = {
  name: string;
  description: string;
};

export type McpInspectResult = {
  reachable: boolean;
  status: McpServerStatus;
  tools: McpTool[];
  error: string;
};

export type McpOAuthStart = {
  redirectUrl: string;
  authorizationServer: string;
};

function asString(v: unknown): string {
  return typeof v === "string" ? v : "";
}

function asHeaders(v: unknown): Record<string, string> {
  if (!v || typeof v !== "object") {
    return {};
  }
  const out: Record<string, string> = {};
  for (const [k, val] of Object.entries(v as Record<string, unknown>)) {
    if (typeof val === "string") {
      out[k] = val;
    }
  }
  return out;
}

export function parseMcpServers(json: unknown): McpServerRow[] {
  if (!json || typeof json !== "object") {
    return [];
  }
  const servers = (json as Record<string, unknown>).servers;
  if (!Array.isArray(servers)) {
    return [];
  }
  const out: McpServerRow[] = [];
  for (const raw of servers) {
    if (!raw || typeof raw !== "object") {
      continue;
    }
    const s = raw as Record<string, unknown>;
    if (typeof s.name !== "string") {
      continue;
    }
    out.push({
      name: s.name,
      url: asString(s.url),
      description: asString(s.description),
      enabled: s.enabled === true,
      isOrgScoped: s.is_org_scoped === true,
      isAllProjects: s.is_all_projects === true,
      headers: asHeaders(s.headers),
      projectIds: Array.isArray(s.project_ids)
        ? (s.project_ids as unknown[]).filter((v): v is string => typeof v === "string")
        : [],
      status: asString(s.status) || "static",
    });
  }
  out.sort((a, b) => a.name.localeCompare(b.name));
  return out;
}

export function parseMcpInspect(json: unknown): McpInspectResult {
  const o = (json && typeof json === "object" ? json : {}) as Record<string, unknown>;
  const tools: McpTool[] = [];
  if (Array.isArray(o.tools)) {
    for (const raw of o.tools) {
      if (raw && typeof raw === "object") {
        const t = raw as Record<string, unknown>;
        if (typeof t.name === "string") {
          tools.push({ name: t.name, description: asString(t.description) });
        }
      }
    }
  }
  return {
    reachable: o.reachable === true,
    status: asString(o.status) || "static",
    tools,
    error: asString(o.error),
  };
}

export function parseMcpOAuthStart(json: unknown): McpOAuthStart | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  const redirectUrl = asString(o.redirect_url);
  if (!redirectUrl) {
    return null;
  }
  return {
    redirectUrl,
    authorizationServer: asString(o.authorization_server),
  };
}

/** Human label for a computed status. */
export function mcpStatusLabel(status: McpServerStatus): string {
  switch (status) {
    case "connected":
      return "Connected";
    case "needs_authorization":
      return "Needs authorization";
    case "needs_attention":
      return "Needs attention";
    case "static":
      return "Static";
    default:
      return status || "Unknown";
  }
}

// --- Pending OAuth context ----------------------------------------------------
// The public callback (/mcp/oauth/callback) only carries code+state. To POST the
// org/project-scoped complete endpoint it needs the project + server + org it
// started from, so we stash that here at start-time (same-browser, short-lived).

const PENDING_OAUTH_KEY = "wb.mcp.pendingOAuth";

export type PendingMcpOAuth = {
  name: string;
  organizationId: string;
  authorizationServer: string;
};

export function savePendingMcpOAuth(pending: PendingMcpOAuth): void {
  try {
    sessionStorage.setItem(PENDING_OAUTH_KEY, JSON.stringify(pending));
  } catch {
    // Best-effort: private mode / disabled storage just loses the hint.
  }
}

export function readPendingMcpOAuth(): PendingMcpOAuth | null {
  try {
    const raw = sessionStorage.getItem(PENDING_OAUTH_KEY);
    if (!raw) {
      return null;
    }
    const o = JSON.parse(raw) as Record<string, unknown>;
    if (typeof o.name !== "string") {
      return null;
    }
    return {
      name: o.name,
      organizationId: asString(o.organizationId),
      authorizationServer: asString(o.authorizationServer),
    };
  } catch {
    return null;
  }
}

export function clearPendingMcpOAuth(): void {
  try {
    sessionStorage.removeItem(PENDING_OAUTH_KEY);
  } catch {
    // ignore
  }
}

// --- mcp.json import ----------------------------------------------------------
// Accepts a standard `{ "mcpServers": { name: { url, headers? } } }` block and
// maps remote HTTP entries to upsert bodies. stdio entries (command/args) are
// rejected — v1 is remote HTTP only.

export type McpJsonEntry = {
  name: string;
  url: string;
  description: string;
  headers: Record<string, string>;
};

export type McpJsonParse = {
  entries: McpJsonEntry[];
  rejected: Array<{ name: string; reason: string }>;
};

export function parseMcpJsonImport(text: string): McpJsonParse {
  const result: McpJsonParse = { entries: [], rejected: [] };
  let doc: unknown;
  try {
    doc = JSON.parse(text);
  } catch {
    throw new Error("Not valid JSON.");
  }
  if (!doc || typeof doc !== "object") {
    throw new Error("Expected an object with an `mcpServers` key.");
  }
  // Accept both the wrapped `{ mcpServers: {...} }` and a bare map.
  const root = doc as Record<string, unknown>;
  const servers =
    root.mcpServers && typeof root.mcpServers === "object"
      ? (root.mcpServers as Record<string, unknown>)
      : root;

  for (const [name, raw] of Object.entries(servers)) {
    if (!raw || typeof raw !== "object") {
      result.rejected.push({ name, reason: "not an object" });
      continue;
    }
    const cfg = raw as Record<string, unknown>;
    if (cfg.command !== undefined || cfg.args !== undefined) {
      result.rejected.push({ name, reason: "stdio not supported (v1 is remote HTTP only)" });
      continue;
    }
    const url = asString(cfg.url);
    if (!url) {
      result.rejected.push({ name, reason: "missing url" });
      continue;
    }
    result.entries.push({
      name,
      url,
      description: asString(cfg.description),
      headers: asHeaders(cfg.headers),
    });
  }
  return result;
}
