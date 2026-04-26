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
  /** Optional raw headers block: `Name: value` per line. */
  rawHeaders?: string;
  /** Serialized as JSON when defined (except GET/HEAD). */
  body?: unknown;
};

export type ApiFetchOk = { ok: true; status: number; json: unknown };
export type ApiFetchErr = { ok: false; status: number; text: string; json: unknown | undefined };
export type ApiFetchResult = ApiFetchOk | ApiFetchErr;

export function parseRawHeaders(raw: string): Array<{ name: string; value: string }> {
  const entries: Array<{ name: string; value: string }> = [];
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) {
      continue;
    }
    const idx = trimmed.indexOf(":");
    if (idx <= 0) {
      continue;
    }
    const name = trimmed.slice(0, idx).trim();
    const value = trimmed.slice(idx + 1).trim();
    if (!name) {
      continue;
    }
    entries.push({ name, value });
  }
  return entries;
}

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
  if (input.rawHeaders?.trim()) {
    for (const header of parseRawHeaders(input.rawHeaders)) {
      headers.set(header.name, header.value);
    }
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

export type OtpFetchInput = {
  useProxy: boolean;
  apiBaseUrl: string;
  rawHeaders?: string;
};

export function requestOtp(
  input: OtpFetchInput & { email: string },
): Promise<ApiFetchResult> {
  return apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "POST",
    path: "/v1/auth/otp",
    withOrgHeader: false,
    body: { email: input.email },
    rawHeaders: input.rawHeaders,
  });
}

export function verifyOtp(
  input: OtpFetchInput & { email: string; code: string },
): Promise<ApiFetchResult> {
  return apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "POST",
    path: "/v1/auth/otp/verify",
    withOrgHeader: false,
    body: { email: input.email, code: input.code },
    rawHeaders: input.rawHeaders,
  });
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
