import { requestUrl } from "./api";

/** Parsed shape of the storage GET responses (`{ hasImage, signedUrl }`). */
export type ImageUrlState = { hasImage: boolean; signedUrl: string };

export function parseImageUrl(json: unknown): ImageUrlState {
  if (!json || typeof json !== "object") {
    return { hasImage: false, signedUrl: "" };
  }
  const o = json as Record<string, unknown>;
  return {
    hasImage: o.hasImage === true,
    signedUrl: typeof o.signedUrl === "string" ? o.signedUrl : "",
  };
}

export type StorageSession = {
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId?: string;
  withOrgHeader: boolean;
};

export type UploadResult = { ok: true; signedUrl: string } | { ok: false; error: string };

/**
 * uploadImageBytes PUTs the raw image bytes to a storage endpoint. The storage
 * routes expect the image body with its own Content-Type (not JSON), so this
 * bypasses the JSON `apiFetch` helper. It returns the fresh signed URL the
 * handler mints on success.
 */
export async function uploadImageBytes(
  session: StorageSession,
  path: string,
  file: File,
): Promise<UploadResult> {
  const url = requestUrl(session.useProxy, session.apiBaseUrl, path);
  const headers = new Headers();
  headers.set("Content-Type", file.type || "application/octet-stream");
  const token = session.bearerToken.trim();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (session.withOrgHeader && session.organizationId?.trim()) {
    headers.set("X-Organization-Id", session.organizationId.trim());
  }

  let res: Response;
  try {
    res = await fetch(url, { method: "PUT", headers, body: file });
  } catch (e) {
    return { ok: false, error: e instanceof Error ? e.message : "network error" };
  }

  const text = await res.text();
  let json: unknown;
  try {
    json = text ? (JSON.parse(text) as unknown) : undefined;
  } catch {
    json = undefined;
  }

  if (!res.ok) {
    return { ok: false, error: errorFromBody(json, text, res.status) };
  }
  const o = json && typeof json === "object" ? (json as Record<string, unknown>) : {};
  return { ok: true, signedUrl: typeof o.signedUrl === "string" ? o.signedUrl : "" };
}

function errorFromBody(json: unknown, text: string, status: number): string {
  if (json && typeof json === "object") {
    const o = json as Record<string, unknown>;
    if (typeof o.error === "string") return o.error;
    if (typeof o.message === "string") return o.message;
  }
  return text || `HTTP ${status}`;
}
