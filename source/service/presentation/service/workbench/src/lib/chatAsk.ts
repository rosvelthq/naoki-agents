import type { ChatSseFrame } from "@/lib/chatSse";

export const ASK_USER_TOOL = "naoki_ask_user";

export type AskUserKind = "confirm" | "choice";

export type AskUserQuestion = {
  kind: AskUserKind;
  question: string;
  options: string[];
  allowCustom: boolean;
  toolCallId?: string;
};

function record(v: unknown): Record<string, unknown> | null {
  if (!v || typeof v !== "object" || Array.isArray(v)) {
    return null;
  }
  return v as Record<string, unknown>;
}

function stringArray(v: unknown): string[] {
  if (!Array.isArray(v)) {
    return [];
  }
  return v.filter((x): x is string => typeof x === "string" && x.trim() !== "");
}

/**
 * parseAskUserFrame returns the interactive question when the frame is a
 * `tool_call_started` for the ask-user tool, otherwise null.
 */
export function parseAskUserFrame(frame: ChatSseFrame): AskUserQuestion | null {
  if (frame.event !== "tool_call_started") {
    return null;
  }
  const o = record(frame.data);
  if (!o || o.name !== ASK_USER_TOOL) {
    return null;
  }
  const args = parseArgs(o.args);
  const question = args && typeof args.question === "string" ? args.question.trim() : "";
  if (!question) {
    return null;
  }
  const kind: AskUserKind = args && args.kind === "choice" ? "choice" : "confirm";
  const options = args ? stringArray(args.options) : [];
  // allow_custom defaults to true for choices.
  const allowCustom =
    args && typeof args.allow_custom === "boolean" ? args.allow_custom : true;
  const toolCallId =
    typeof o.call_id === "string" && o.call_id.trim() ? o.call_id.trim() : undefined;
  return { kind, question, options, allowCustom, toolCallId };
}

function parseArgs(v: unknown): Record<string, unknown> | null {
  const asObj = record(v);
  if (asObj) {
    return asObj;
  }
  if (typeof v === "string" && v.trim()) {
    try {
      return record(JSON.parse(v));
    } catch {
      return null;
    }
  }
  return null;
}
