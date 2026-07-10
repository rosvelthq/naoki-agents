// Chat modes mirror the backend's send modes. The selected mode is sent with
// each message and decides which tools the assistant may use.

export type ChatMode = "agent" | "ask" | "web" | "plan";

type ChatModeMeta = {
  value: ChatMode;
  label: string;
  hint: string;
};

export const CHAT_MODES: ChatModeMeta[] = [
  { value: "agent", label: "Agent", hint: "Read, create, update, delete, plan, and search the web." },
  { value: "ask", label: "Ask", hint: "Read-only. Answer workspace questions and search the web when asked; no changes." },
  { value: "web", label: "Web", hint: "Read workspace data and search the web; no changes." },
  { value: "plan", label: "Plan", hint: "Generate a plan from an idea, with web research when asked." },
];

export const DEFAULT_CHAT_MODE: ChatMode = "agent";

export function chatModeHint(mode: ChatMode): string {
  return CHAT_MODES.find((m) => m.value === mode)?.hint ?? "";
}
