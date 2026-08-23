import { apiErrorMessage, apiFetch } from "@/lib/api";

export type SessionInboundItem = {
  id: string;
  content: string;
  delivery: "after_turn" | "next_iteration" | string;
  messageId?: string;
  attachmentIds?: string[];
  createdAt?: string;
};

export type EnqueueSessionInboundResult =
  | { ok: true; inboundId: string; messageId: string; delivery: string }
  | { ok: false; status: number; message: string };

export type PressureSessionInboundResult =
  | { ok: true; delivery: string; updatedCount: number }
  | { ok: false; status: number; message: string };

type SessionApiBase = {
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
  ticketId: string;
};

function failFrom(res: { ok: false; status: number; text: string; json: unknown | undefined }): {
  ok: false;
  status: number;
  message: string;
} {
  return { ok: false, status: res.status, message: apiErrorMessage(res) };
}

export async function listSessionInbound(
  input: SessionApiBase,
): Promise<{ ok: true; items: SessionInboundItem[] } | { ok: false; status: number; message: string }> {
  const res = await apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "GET",
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/inbound`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    withOrgHeader: true,
  });
  if (!res.ok) {
    return failFrom(res);
  }
  const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
  const raw = Array.isArray(body.items) ? body.items : [];
  const items: SessionInboundItem[] = [];
  for (const row of raw) {
    if (!row || typeof row !== "object") continue;
    const o = row as Record<string, unknown>;
    if (typeof o.id !== "string") continue;
    items.push({
      id: o.id,
      content: typeof o.content === "string" ? o.content : "",
      delivery: typeof o.delivery === "string" ? o.delivery : "after_turn",
      messageId: typeof o.messageId === "string" ? o.messageId : undefined,
      attachmentIds: Array.isArray(o.attachmentIds)
        ? o.attachmentIds.filter((x): x is string => typeof x === "string")
        : undefined,
      createdAt: typeof o.createdAt === "string" ? o.createdAt : undefined,
    });
  }
  return { ok: true, items };
}

export async function enqueueSessionInbound(
  input: SessionApiBase & { content: string; attachmentIds?: string[]; model?: string },
): Promise<EnqueueSessionInboundResult> {
  const res = await apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "POST",
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/inbound`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    withOrgHeader: true,
    body: {
      content: input.content,
      attachmentIds: input.attachmentIds?.length ? input.attachmentIds : undefined,
      model: input.model,
    },
  });
  if (!res.ok) {
    return failFrom(res);
  }
  const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
  return {
    ok: true,
    inboundId: typeof body.inboundId === "string" ? body.inboundId : "",
    messageId: typeof body.messageId === "string" ? body.messageId : "",
    delivery: typeof body.delivery === "string" ? body.delivery : "after_turn",
  };
}

export async function pressureSessionInbound(
  input: SessionApiBase & { mode?: "next_iteration" | "after_turn" },
): Promise<PressureSessionInboundResult> {
  const res = await apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "POST",
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/inbound/pressure`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    withOrgHeader: true,
    body: { mode: input.mode ?? "next_iteration" },
  });
  if (!res.ok) {
    return failFrom(res);
  }
  const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
  return {
    ok: true,
    delivery: typeof body.delivery === "string" ? body.delivery : "next_iteration",
    updatedCount: typeof body.updatedCount === "number" ? body.updatedCount : 0,
  };
}

export async function updateSessionInbound(
  input: SessionApiBase & { inboundId: string; content: string; attachmentIds?: string[] },
): Promise<{ ok: true } | { ok: false; status: number; message: string }> {
  const res = await apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "PATCH",
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/inbound/${encodeURIComponent(input.inboundId)}`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    withOrgHeader: true,
    body: {
      content: input.content,
      attachmentIds: input.attachmentIds?.length ? input.attachmentIds : undefined,
    },
  });
  if (!res.ok) {
    return failFrom(res);
  }
  return { ok: true };
}

export async function deleteSessionInbound(
  input: SessionApiBase & { inboundId: string },
): Promise<{ ok: true } | { ok: false; status: number; message: string }> {
  const res = await apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "DELETE",
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/inbound/${encodeURIComponent(input.inboundId)}`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    withOrgHeader: true,
  });
  if (!res.ok) {
    return failFrom(res);
  }
  return { ok: true };
}

export async function interruptSession(
  input: SessionApiBase,
): Promise<{ ok: true; interrupted: boolean; leaseHeld: boolean } | { ok: false; status: number; message: string }> {
  const res = await apiFetch({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    method: "POST",
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/interrupt`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    withOrgHeader: true,
    body: {},
  });
  if (!res.ok) {
    return failFrom(res);
  }
  const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
  return {
    ok: true,
    interrupted: body.interrupted === true,
    leaseHeld: body.leaseHeld === true,
  };
}
