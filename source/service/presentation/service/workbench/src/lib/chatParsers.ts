import type { ChatConversationRow, ChatMessageRole, ChatMessageRow } from "@/app/types";

function str(v: unknown): string {
  return typeof v === "string" ? v : "";
}

function nullableStr(v: unknown): string | null {
  if (v === null || v === undefined) {
    return null;
  }
  return typeof v === "string" ? v : null;
}

function isChatMessageRole(v: unknown): v is ChatMessageRole {
  return v === "user" || v === "assistant" || v === "tool_result";
}

export function parseChatConversation(json: unknown): ChatConversationRow | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  if (typeof o.id !== "string") {
    return null;
  }
  return {
    id: o.id,
    title: nullableStr(o.title),
    createdAt: str(o.created_at),
    updatedAt: str(o.updated_at),
    archivedAt: nullableStr(o.archived_at),
  };
}

export function parseChatConversations(json: unknown): ChatConversationRow[] {
  if (!json || typeof json !== "object") {
    return [];
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.conversations)) {
    return [];
  }
  const out: ChatConversationRow[] = [];
  for (const item of o.conversations) {
    const parsed = parseChatConversation(item);
    if (parsed) {
      out.push(parsed);
    }
  }
  return out;
}

export function parseChatMessage(json: unknown): ChatMessageRow | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  if (typeof o.id !== "string" || !isChatMessageRole(o.role)) {
    return null;
  }
  const position = typeof o.position === "number" ? o.position : Number(o.position);
  if (!Number.isFinite(position)) {
    return null;
  }
  return {
    id: o.id,
    position,
    role: o.role,
    accountId: nullableStr(o.account_id),
    content: o.content,
    createdAt: str(o.created_at),
    interrupted: o.interrupted === true,
  };
}

export function parseChatMessages(json: unknown): ChatMessageRow[] {
  if (!json || typeof json !== "object") {
    return [];
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.messages)) {
    return [];
  }
  const out: ChatMessageRow[] = [];
  for (const item of o.messages) {
    const parsed = parseChatMessage(item);
    if (parsed) {
      out.push(parsed);
    }
  }
  return out;
}
