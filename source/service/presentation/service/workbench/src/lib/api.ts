/** Build URL for calling the presentation service (proxy or absolute base). */
export function normalizePath(p: string): string {
  const t = p.trim();
  if (t === "") {
    return "/";
  }
  return t.startsWith("/") ? t : `/${t}`;
}

export function requestUrl(useProxy: boolean, apiBaseUrl: string, path: string): string {
  const p = normalizePath(path);
  if (useProxy) {
    return `/api${p}`;
  }
  const base = apiBaseUrl.replace(/\/$/, "");
  return `${base}${p}`;
}

export type ApiFetchInput = {
  useProxy: boolean;
  apiBaseUrl: string;
  method: string;
  path: string;
  bearerToken?: string;
  organizationId?: string;
  /** When true, sends `X-Organization-Id` if `organizationId` is non-empty. */
  withOrgHeader: boolean;
  /** Serialized as JSON when defined (except GET/HEAD). */
  body?: unknown;
};

export type ApiFetchOk = { ok: true; status: number; json: unknown };
export type ApiFetchErr = { ok: false; status: number; text: string; json: unknown | undefined };
export type ApiFetchResult = ApiFetchOk | ApiFetchErr;

export async function apiFetch(input: ApiFetchInput): Promise<ApiFetchResult> {
  const m = input.method.toUpperCase();
  const url = requestUrl(input.useProxy, input.apiBaseUrl, input.path);
  const sendsBody =
    input.body !== undefined && m !== "GET" && m !== "HEAD" && m !== "TRACE";

  const headers = new Headers();
  if (sendsBody) {
    headers.set("Content-Type", "application/json");
  }
  const token = input.bearerToken?.trim();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (input.withOrgHeader && input.organizationId?.trim()) {
    headers.set("X-Organization-Id", input.organizationId.trim());
  }

  const res = await fetch(url, {
    method: m,
    headers,
    body: sendsBody ? JSON.stringify(input.body) : undefined,
  });

  const text = await res.text();
  let json: unknown;
  if (text) {
    try {
      json = JSON.parse(text) as unknown;
    } catch {
      json = undefined;
    }
  } else {
    json = undefined;
  }

  if (!res.ok) {
    return { ok: false, status: res.status, text, json };
  }
  return { ok: true, status: res.status, json };
}

export function apiErrorMessage(result: ApiFetchErr): string {
  if (result.json && typeof result.json === "object" && result.json !== null) {
    const o = result.json as Record<string, unknown>;
    if (typeof o.error === "string") {
      return o.error;
    }
    if (typeof o.message === "string") {
      return o.message;
    }
  }
  return result.text || `HTTP ${result.status}`;
}
