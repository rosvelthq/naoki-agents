import type { ChatMessageRole } from "@/app/types";

export type SessionToolCall = {
  id: string;
  name: string;
  arguments?: string;
  status?: string;
  preview?: string;
};

export type SessionThreadItem =
  | { type: "prose"; id: string; role: "user" | "assistant" | "system"; text: string; createdAt: string }
  | {
      type: "assistant_tools";
      id: string;
      text: string;
      toolCalls: SessionToolCall[];
      createdAt: string;
    }
  | {
      type: "tool_result";
      id: string;
      toolCallId: string;
      toolName: string;
      content: string;
      error?: string;
      createdAt: string;
    };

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
    });
  }
  return out;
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

/** Map API session messages into UI thread items (prose vs tools). */
export function parseSessionThreadItems(
  rows: Array<{ id: string; author: string; message: string; createdAt: string }>,
): SessionThreadItem[] {
  const items: SessionThreadItem[] = [];
  for (const row of rows) {
    const env = parseEnvelope(row.message);
    if (!env) {
      if (row.message.startsWith("tool_calls:")) {
        items.push({
          type: "assistant_tools",
          id: row.id,
          text: "",
          toolCalls: [{ id: row.id, name: "tool", arguments: row.message }],
          createdAt: row.createdAt,
        });
        continue;
      }
      const role = authorToRole(row.author);
      if (role === "system") {
        items.push({ type: "prose", id: row.id, role: "system", text: row.message, createdAt: row.createdAt });
      } else {
        items.push({
          type: "prose",
          id: row.id,
          role: role === "user" ? "user" : "assistant",
          text: row.message,
          createdAt: row.createdAt,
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
      });
      continue;
    }

    if (env.kind === "assistant") {
      const toolCalls = parseToolCalls(env.tool_calls);
      const text = typeof env.text === "string" ? env.text : "";
      if (text.trim()) {
        items.push({
          type: "prose",
          id: `${row.id}-prose`,
          role: "assistant",
          text,
          createdAt: row.createdAt,
        });
      }
      if (toolCalls.length > 0) {
        items.push({
          type: "assistant_tools",
          id: row.id,
          text: "",
          toolCalls,
          createdAt: row.createdAt,
        });
      } else if (!text.trim()) {
        items.push({
          type: "prose",
          id: row.id,
          role: "assistant",
          text: "",
          createdAt: row.createdAt,
        });
      }
      continue;
    }

    // prose
    const role = authorToRole(row.author);
    items.push({
      type: "prose",
      id: row.id,
      role: role === "user" ? "user" : role === "system" ? "system" : "assistant",
      text: typeof env.text === "string" ? env.text : row.message,
      createdAt: row.createdAt,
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
            return { ...tc, status: tc.status || "ok" };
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

/** Truncate tool output for collapsed preview. */
export function toolPreview(content: string, max = 120): string {
  const oneLine = content.replace(/\s+/g, " ").trim();
  if (oneLine.length <= max) {
    return oneLine;
  }
  return `${oneLine.slice(0, max)}…`;
}
