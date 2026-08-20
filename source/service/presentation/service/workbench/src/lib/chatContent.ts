import type { ChatMessageRole } from "@/app/types";
import {
  parseMessageAttachmentsFromContent,
  type MessageAttachmentView,
} from "@/lib/threadAttachments";

function record(v: unknown): Record<string, unknown> | null {
  if (!v || typeof v !== "object" || Array.isArray(v)) {
    return null;
  }
  return v as Record<string, unknown>;
}

/** Human-readable preview for persisted chat message `content` JSON. */
export function chatMessagePreview(content: unknown, role: ChatMessageRole): string {
  const o = record(content);
  if (!o) {
    return "";
  }

  if (role === "user" || role === "assistant") {
    const text = typeof o.text === "string" ? o.text : "";
    if (text.trim() !== "") {
      return text;
    }
    if (role === "assistant" && Array.isArray(o.tool_calls) && o.tool_calls.length > 0) {
      const names = o.tool_calls
        .map((tc) => {
          const row = record(tc);
          return row && typeof row.tool_name === "string" ? row.tool_name : null;
        })
        .filter((name): name is string => Boolean(name));
      if (names.length > 0) {
        return `[tool calls: ${names.join(", ")}]`;
      }
    }
    return "";
  }

  if (role === "tool_result") {
    if (typeof o.error === "string" && o.error.trim() !== "") {
      return `Error: ${o.error}`;
    }
    if (typeof o.output === "string") {
      return o.output;
    }
  }

  try {
    return JSON.stringify(content, null, 2);
  } catch {
    return "";
  }
}

/** Image attachments stored in persisted user `content` JSON. */
export function chatMessageAttachments(content: unknown, role: ChatMessageRole): MessageAttachmentView[] {
  if (role !== "user") {
    return [];
  }
  return parseMessageAttachmentsFromContent(content);
}
