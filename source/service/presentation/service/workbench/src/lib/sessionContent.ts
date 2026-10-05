import type { ChatMessageRole } from "@/app/types";
import type { MessageAttachmentView } from "@/lib/threadAttachments";
import { parseMessageAttachmentsFromApi } from "@/lib/threadAttachments";

export type SessionToolCall = {
  id: string;
  name: string;
  arguments?: string;
  status?: string;
  preview?: string;
  interaction?: {
    kind: "confirm" | "choice";
    question: string;
    options?: string[];
    allowCustom: boolean;
  };
};

export type SessionThreadItem =
  | {
      type: "prose";
      id: string;
      role: "user" | "assistant" | "system";
      text: string;
      /** Row insert time (enqueue for deferred inbound). */
      createdAt: string;
      /** Agent reading order; set when inbound is claimed or row is published. */
      publishedAt?: string;
      attachments?: MessageAttachmentView[];
      /** Server-resolved email for a user author, when available on /v2. */
      author?: string;
    }
  | {
      type: "assistant_tools";
      id: string;
      text: string;
      toolCalls: SessionToolCall[];
      createdAt: string;
      publishedAt?: string;
    }
  | {
      type: "tool_result";
      id: string;
      toolCallId: string;
      toolName: string;
      content: string;
      error?: string;
      createdAt: string;
      publishedAt?: string;
    };

type ApiToolCall = {
  id?: string;
  name?: string;
  humanPreview?: string;
  position?: number;
  interaction?: {
    kind?: string;
    question?: string;
    options?: unknown;
    allowCustom?: boolean;
  };
};

/** TODO: remove — JSON message envelopes are gone. */
type Envelope = {
  v?: number;
  kind?: string;
  text?: string;
  tool_calls?: unknown[];
  tool_call_id?: string;
  tool_name?: string;
  content?: string;
  error?: string;
};

function record(v: unknown): Record<string, unknown> | null {
  if (!v || typeof v !== "object" || Array.isArray(v)) {
    return null;
  }
  return v as Record<string, unknown>;
}

/** TODO: remove with Envelope type — JSON message envelopes are gone. */
function parseEnvelope(raw: string): Envelope | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith("{")) {
    return null;
  }
  try {
    const o = JSON.parse(trimmed) as Envelope;
    if (o.v !== 1 || typeof o.kind !== "string") {
      return null;
    }
    return o;
  } catch {
    return null;
  }
}

function parseToolCalls(raw: unknown): SessionToolCall[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  const out: SessionToolCall[] = [];
  for (const item of raw) {
    const row = record(item);
    if (!row || typeof row.id !== "string" || typeof row.name !== "string") {
      continue;
    }
    out.push({
      id: row.id,
      name: row.name,
      arguments: typeof row.arguments === "string" ? row.arguments : undefined,
      preview: typeof row.humanPreview === "string" ? row.humanPreview : undefined,
    });
  }
  return out;
}

function apiToolCalls(raw: unknown): SessionToolCall[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  const out: SessionToolCall[] = [];
  for (const item of raw) {
    const row = item as ApiToolCall;
    if (!row || typeof row.id !== "string" || typeof row.name !== "string") {
      continue;
    }
    const call: SessionToolCall = {
      id: row.id,
      name: row.name,
      preview: typeof row.humanPreview === "string" ? row.humanPreview : row.name,
    };
    const inter = row.interaction;
    if (inter && typeof inter.question === "string" && inter.question.trim()) {
      call.interaction = {
        kind: inter.kind === "choice" ? "choice" : "confirm",
        question: inter.question.trim(),
        options: Array.isArray(inter.options)
          ? inter.options.filter((x): x is string => typeof x === "string" && x.trim() !== "")
          : [],
        allowCustom: typeof inter.allowCustom === "boolean" ? inter.allowCustom : true,
      };
    }
    out.push(call);
  }
  return out;
}

/** Pending ask_user after reload (last unanswered interaction in thread order). */
export function findPendingAskFromSessionItems(
  items: SessionThreadItem[],
): {
  kind: "confirm" | "choice";
  question: string;
  options: string[];
  allowCustom: boolean;
  toolCallId?: string;
} | null {
  let pending: {
    kind: "confirm" | "choice";
    question: string;
    options: string[];
    allowCustom: boolean;
    toolCallId?: string;
  } | null = null;

  for (const item of items) {
    if (item.type !== "assistant_tools") {
      continue;
    }
    for (const tc of item.toolCalls) {
      const inter = tc.interaction;
      if (!inter?.question) {
        continue;
      }
      // Coalesce marks answered tools with ok/error; unanswered stay without status.
      if (tc.status === "ok" || tc.status === "error") {
        continue;
      }
      pending = {
        kind: inter.kind,
        question: inter.question,
        options: inter.options ?? [],
        allowCustom: inter.allowCustom,
        toolCallId: tc.id,
      };
    }
  }
  return pending;
}

export function authorToRole(author: string): ChatMessageRole | "system" {
  switch (author) {
    case "USER":
      return "user";
    case "SYSTEM":
      return "system";
    default:
      return "assistant";
  }
}

/** Legacy periodic markers — no longer written; hide leftover thread rows. */
function isLegacyLoopSnapshot(text: string): boolean {
  return text.trimStart().startsWith("LOOP snapshot after turn");
}

type SessionMessageRow = {
  id: string;
  author: string;
  message: string;
  createdAt: string;
  publishedAt?: string;
  kind?: string;
  toolCallId?: string;
  toolName?: string;
  toolCalls?: unknown;
  attachments?: MessageAttachmentView[];
};

function rowPublishedAt(row: SessionMessageRow): string | undefined {
  return row.publishedAt || undefined;
}

/** Map API session or thread messages into UI thread items. */
export function parseSessionThreadItems(rows: SessionMessageRow[]): SessionThreadItem[] {
  const items: SessionThreadItem[] = [];
  for (const row of rows) {
    const kind = row.kind?.trim();
    if (kind === "tool_result") {
      items.push({
        type: "tool_result",
        id: row.id,
        toolCallId: row.toolCallId?.trim() || row.id,
        toolName: row.toolName?.trim() || "tool",
        content: row.message,
        createdAt: row.createdAt,
        publishedAt: rowPublishedAt(row),
      });
      continue;
    }
    if (kind === "assistant") {
      const toolCalls = apiToolCalls(row.toolCalls);
      const text = row.message ?? "";
      // Prose keeps row id; tools get a suffix so same published_at sorts speak→tools.
      if (text.trim()) {
        items.push({
          type: "prose",
          id: row.id,
          role: "assistant",
          text,
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
      }
      if (toolCalls.length > 0) {
        items.push({
          type: "assistant_tools",
          id: `${row.id}-tools`,
          text: "",
          toolCalls,
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
      } else if (!text.trim()) {
        items.push({
          type: "prose",
          id: row.id,
          role: "assistant",
          text: "",
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
      }
      continue;
    }
    if (kind === "prose") {
      const role = authorToRole(row.author);
      if (role === "system" && isLegacyLoopSnapshot(row.message)) {
        continue;
      }
      items.push({
        type: "prose",
        id: row.id,
        role: role === "user" ? "user" : role === "system" ? "system" : "assistant",
        text: row.message,
        createdAt: row.createdAt,
        publishedAt: rowPublishedAt(row),
        attachments: role === "user" ? row.attachments : undefined,
      });
      continue;
    }

    // TODO: remove JSON envelope parse — no prod rows; dead after typed kind columns.
    const env = parseEnvelope(row.message);
    if (!env) {
      if (row.message.startsWith("tool_calls:")) {
        items.push({
          type: "assistant_tools",
          id: row.id,
          text: "",
          toolCalls: [{ id: row.id, name: "tool", arguments: row.message }],
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
        continue;
      }
      const role = authorToRole(row.author);
      if (role === "system") {
        if (isLegacyLoopSnapshot(row.message)) {
          continue;
        }
        items.push({
          type: "prose",
          id: row.id,
          role: "system",
          text: row.message,
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
      } else {
        items.push({
          type: "prose",
          id: row.id,
          role: role === "user" ? "user" : "assistant",
          text: row.message,
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
          attachments: role === "user" ? row.attachments : undefined,
        });
      }
      continue;
    }

    if (env.kind === "tool_result") {
      items.push({
        type: "tool_result",
        id: row.id,
        toolCallId: typeof env.tool_call_id === "string" ? env.tool_call_id : row.id,
        toolName: typeof env.tool_name === "string" ? env.tool_name : "tool",
        content: typeof env.content === "string" ? env.content : "",
        error: typeof env.error === "string" ? env.error : undefined,
        createdAt: row.createdAt,
        publishedAt: rowPublishedAt(row),
      });
      continue;
    }

    if (env.kind === "assistant") {
      const toolCalls = parseToolCalls(env.tool_calls);
      const text = typeof env.text === "string" ? env.text : "";
      if (text.trim()) {
        items.push({
          type: "prose",
          id: row.id,
          role: "assistant",
          text,
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
      }
      if (toolCalls.length > 0) {
        items.push({
          type: "assistant_tools",
          id: `${row.id}-tools`,
          text: "",
          toolCalls,
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
      } else if (!text.trim()) {
        items.push({
          type: "prose",
          id: row.id,
          role: "assistant",
          text: "",
          createdAt: row.createdAt,
          publishedAt: rowPublishedAt(row),
        });
      }
      continue;
    }

    const role = authorToRole(row.author);
    const text = typeof env.text === "string" ? env.text : row.message;
    if (role === "system" && isLegacyLoopSnapshot(text)) {
      continue;
    }
    items.push({
      type: "prose",
      id: row.id,
      role: role === "user" ? "user" : role === "system" ? "system" : "assistant",
      text,
      createdAt: row.createdAt,
      publishedAt: rowPublishedAt(row),
      attachments: role === "user" ? row.attachments : undefined,
    });
  }
  return coalesceToolResultsIntoGroups(items);
}

/**
 * Persist stores assistant tool_calls AND tool_result rows. UI should show one chip
 * per call (with result as expandable detail), not a second solo row.
 */
function coalesceToolResultsIntoGroups(items: SessionThreadItem[]): SessionThreadItem[] {
  const resultsByCallID = new Map<string, Extract<SessionThreadItem, { type: "tool_result" }>>();
  const knownCallIDs = new Set<string>();

  for (const item of items) {
    if (item.type === "assistant_tools") {
      for (const tc of item.toolCalls) {
        knownCallIDs.add(tc.id);
      }
    }
    if (item.type === "tool_result") {
      resultsByCallID.set(item.toolCallId, item);
    }
  }

  const out: SessionThreadItem[] = [];
  for (const item of items) {
    if (item.type === "tool_result") {
      if (knownCallIDs.has(item.toolCallId)) {
        continue;
      }
      out.push(item);
      continue;
    }
    if (item.type === "assistant_tools") {
      out.push({
        ...item,
        toolCalls: item.toolCalls.map((tc) => {
          const result = resultsByCallID.get(tc.id);
          if (!result) {
            return { ...tc, status: undefined };
          }
          const name =
            result.toolName && result.toolName !== "tool" ? result.toolName : tc.name;
          return {
            ...tc,
            name,
            status: result.error ? "error" : "ok",
            preview: result.error || result.content || tc.preview,
          };
        }),
      });
      continue;
    }
    out.push(item);
  }
  return out;
}

export function parseSessionMessageRows(json: unknown): SessionMessageRow[] {
  if (!json || typeof json !== "object") {
    return [];
  }
  const body = json as Record<string, unknown>;
  const rawItems = Array.isArray(body.items) ? body.items : [];
  const rows: SessionMessageRow[] = [];
  for (const raw of rawItems) {
    if (!raw || typeof raw !== "object") {
      continue;
    }
    const m = raw as Record<string, unknown>;
    if (typeof m.id !== "string" || typeof m.message !== "string") {
      continue;
    }
    rows.push({
      id: m.id,
      author: typeof m.author === "string" ? m.author : "AGENT",
      message: m.message,
      createdAt: typeof m.createdAt === "string" ? m.createdAt : "",
      publishedAt:
        typeof m.publishedAt === "string" && m.publishedAt
          ? m.publishedAt
          : undefined,
      kind: typeof m.kind === "string" ? m.kind : undefined,
      toolCallId: typeof m.toolCallId === "string" ? m.toolCallId : undefined,
      toolName: typeof m.toolName === "string" ? m.toolName : undefined,
      toolCalls: m.toolCalls,
      attachments: parseMessageAttachmentsFromApi(m.attachments),
    });
  }
  return rows;
}

/** Truncate tool output for collapsed preview. */
export function toolPreview(content: string, max = 120): string {
  const oneLine = content.replace(/\s+/g, " ").trim();
  if (oneLine.length <= max) {
    return oneLine;
  }
  return `${oneLine.slice(0, max)}…`;
}
