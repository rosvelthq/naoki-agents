import { requestUrl } from "./api";
import { uploadImageBytes, type StorageSession, type UploadResult } from "./storageImages";

export type ThreadAttachment = {
  objectId: string;
  signedUrl: string;
  contentType: string;
};

export type PendingAttachment = ThreadAttachment;

/** Attachment metadata for rendered message bubbles (API or persisted content JSON). */
export type MessageAttachmentView = {
  objectId: string;
  contentType: string;
  purpose?: string;
  signedUrl?: string;
};

export function parseMessageAttachmentsFromApi(raw: unknown): MessageAttachmentView[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  const out: MessageAttachmentView[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") {
      continue;
    }
    const o = item as Record<string, unknown>;
    const objectId =
      typeof o.objectId === "string"
        ? o.objectId
        : typeof o.object_id === "string"
          ? o.object_id
          : "";
    if (!objectId.trim()) {
      continue;
    }
    out.push({
      objectId: objectId.trim(),
      contentType:
        typeof o.contentType === "string"
          ? o.contentType
          : typeof o.content_type === "string"
            ? o.content_type
            : "image/jpeg",
      purpose: typeof o.purpose === "string" ? o.purpose : undefined,
      signedUrl:
        typeof o.signedUrl === "string"
          ? o.signedUrl
          : typeof o.signed_url === "string"
            ? o.signed_url
            : undefined,
    });
  }
  return out;
}

export function parseMessageAttachmentsFromContent(content: unknown): MessageAttachmentView[] {
  if (!content || typeof content !== "object" || Array.isArray(content)) {
    return [];
  }
  return parseMessageAttachmentsFromApi((content as Record<string, unknown>).attachments);
}

const MAX_ATTACHMENTS = 4;

export function parseAttachmentUpload(json: unknown): ThreadAttachment | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  if (typeof o.objectId !== "string" || o.objectId.trim() === "") {
    return null;
  }
  return {
    objectId: o.objectId.trim(),
    signedUrl: typeof o.signedUrl === "string" ? o.signedUrl : "",
    contentType: "image/jpeg",
  };
}

/** Upload one image to a thread's attachment endpoint (POST raw bytes). */
export async function uploadThreadAttachment(
  session: StorageSession,
  threadId: string,
  file: File,
): Promise<UploadResult & { attachment?: ThreadAttachment }> {
  const path = `/v1/threads/${encodeURIComponent(threadId)}/attachments`;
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
    res = await fetch(url, { method: "POST", headers, body: file });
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
    const o = json && typeof json === "object" ? (json as Record<string, unknown>) : {};
    const err =
      (typeof o.error === "string" && o.error) ||
      (typeof o.message === "string" && o.message) ||
      text ||
      `HTTP ${res.status}`;
    return { ok: false, error: err };
  }

  const att = parseAttachmentUpload(json);
  if (!att) {
    return { ok: false, error: "invalid upload response" };
  }
  att.contentType = file.type || att.contentType;
  return { ok: true, signedUrl: att.signedUrl, attachment: att };
}

export function canAddAttachment(current: PendingAttachment[]): boolean {
  return current.length < MAX_ATTACHMENTS;
}

export async function uploadThreadAttachments(
  session: StorageSession,
  threadId: string,
  files: File[],
  current: PendingAttachment[],
): Promise<{ attachments: PendingAttachment[]; error?: string }> {
  const out = [...current];
  for (const file of files) {
    if (out.length >= MAX_ATTACHMENTS) {
      return { attachments: out, error: `Maximum ${MAX_ATTACHMENTS} images per message.` };
    }
    const result = await uploadThreadAttachment(session, threadId, file);
    if (!result.ok) {
      return { attachments: out, error: result.error };
    }
    if (result.attachment) {
      out.push(result.attachment);
    }
  }
  return { attachments: out };
}

/** Legacy PUT upload helper for avatars — re-export for callers that still use it. */
export { uploadImageBytes };
