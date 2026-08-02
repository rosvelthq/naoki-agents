import { requestUrl } from "@/lib/api";

export type EnvironmentEndpoint = {
  containerName: string;
  port: number;
  containerPort: number;
  url: string;
  isEntry: boolean;
};

export function endpointKey(ep: EnvironmentEndpoint): string {
  return `${ep.containerName}:${ep.port}`;
}

export function parseEnvironmentEndpoints(raw: unknown): EnvironmentEndpoint[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  const out: EnvironmentEndpoint[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") {
      continue;
    }
    const o = item as Record<string, unknown>;
    const containerName =
      typeof o.container_name === "string" ? o.container_name : "";
    const port = typeof o.port === "number" ? o.port : 0;
    const containerPort =
      typeof o.container_port === "number" ? o.container_port : 0;
    const url = typeof o.url === "string" ? o.url : "";
    const isEntry = o.is_entry === true;
    if (!containerName || port <= 0) {
      continue;
    }
    out.push({ containerName, port, containerPort, url, isEntry });
  }
  return out;
}

export function pickEntryEndpoint(endpoints: EnvironmentEndpoint[]): EnvironmentEndpoint | null {
  return endpoints.find((e) => e.isEntry) ?? endpoints[0] ?? null;
}

/** Normalizes an environment path (leading slash, no open redirects). */
export function normalizeEnvironmentUri(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed || trimmed === "/") {
    return "/";
  }
  let path = trimmed.startsWith("/") ? trimmed : `/${trimmed}`;
  if (path.startsWith("//")) {
    path = path.replace(/^\/+/, "/");
  }
  return path;
}

export function environmentOrigin(url: string): string {
  try {
    return new URL(url).origin;
  } catch {
    return url.replace(/\/$/, "");
  }
}

/** Prefix label shown before the editable path segment (includes trailing slash). */
export function environmentOriginPrefix(url: string): string {
  return `${environmentOrigin(url)}/`;
}

/** Editable path segment (no leading slash; empty = root). */
export function environmentPathDraft(uri: string): string {
  const path = normalizeEnvironmentUri(uri);
  return path === "/" ? "" : path.slice(1);
}

export function environmentPathFromDraft(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) {
    return "/";
  }
  return normalizeEnvironmentUri(`/${trimmed}`);
}

/**
 * POST /v1/environments/{id}/open → environment host /_naoki/session → redirect.
 * Use target = iframe name to bootstrap an embedded environment (CHIPS cookie on environment host).
 * Use target = "_blank" to open in a new tab.
 */
export function openEnvironment(
  environmentId: string,
  useProxy: boolean,
  apiBaseUrl: string,
  bearerToken: string,
  slug: string,
  target = "_blank",
  uri = "/",
): void {
  const id = environmentId.trim();
  const token = bearerToken.trim();
  if (!id || !token) {
    throw new Error("missing environment session");
  }

  const form = document.createElement("form");
  form.method = "POST";
  form.action = requestUrl(
    useProxy,
    apiBaseUrl,
    `/v1/environments/${encodeURIComponent(id)}/open`,
  );
  form.target = target;
  form.rel = "noopener noreferrer";
  form.style.display = "none";

  const tokenInput = document.createElement("input");
  tokenInput.type = "hidden";
  tokenInput.name = "access_token";
  tokenInput.value = token;
  form.appendChild(tokenInput);

  const slugValue = slug.trim();
  if (slugValue) {
    const slugInput = document.createElement("input");
    slugInput.type = "hidden";
    slugInput.name = "slug";
    slugInput.value = slugValue;
    form.appendChild(slugInput);
  }

  const redirect = normalizeEnvironmentUri(uri);
  if (redirect !== "/") {
    const redirectInput = document.createElement("input");
    redirectInput.type = "hidden";
    redirectInput.name = "redirect";
    redirectInput.value = redirect;
    form.appendChild(redirectInput);
  }

  document.body.appendChild(form);
  form.submit();
  form.remove();
}
