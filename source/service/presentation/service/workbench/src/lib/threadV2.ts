import { apiErrorMessage, apiFetch, requestUrl } from "@/lib/api";
import { parseMessageAttachmentsFromApi, type MessageAttachmentView } from "@/lib/threadAttachments";

export type ThreadV2Message = {
  id: string;
  position: number;
  type: "user" | "assistant" | "tool_result" | "event";
  author: { kind: "user" | "agent" | "system"; id?: string };
  turnId?: string;
  parentMessageId?: string;
  toolCallId?: string;
  view: Record<string, unknown>;
  status?: string;
  redacted: boolean;
  publishedAt?: string;
  createdAt: string;
  attachments: MessageAttachmentView[];
};

export type PendingThreadAsk = {
  messageId: string;
  callId: string;
  interaction: {
    kind?: string;
    question?: string;
    options?: unknown;
    allowCustom?: boolean;
  };
};

export type ThreadV2 = {
  id: string;
  type: string;
  title?: string;
  name?: string;
  ticketId?: string;
};

export type ThreadSnapshot = {
  thread: ThreadV2;
  state: { mode: string; agentId: string; runningTurnId: string };
  pendingAsk: PendingThreadAsk | null;
};

export type ThreadMessagesPage = {
  messages: ThreadV2Message[];
  hasMore: boolean;
  authors: Record<string, { email: string }>;
};

export type ThreadSseFrame = { event: string; data: unknown };

export type LiveToolCall = { id: string; name: string; status?: string; preview?: string };
export type LiveThreadMessage = {
  id: string;
  type: "assistant" | "tool_result";
  text: string;
  toolCalls: LiveToolCall[];
  committedPosition?: number;
};
export type TurnEnd = { turnId: string; status: "completed" | "interrupted" | "failed" | string; stopReason?: string };
export type ThreadStreamState = {
  messages: LiveThreadMessage[];
  turnEnds: TurnEnd[];
  streamEnded: boolean;
  error: string | null;
};

export const emptyThreadStream: ThreadStreamState = {
  messages: [],
  turnEnds: [],
  streamEnded: false,
  error: null,
};

function record(value: unknown): Record<string, unknown> | null {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function string(value: unknown): string | undefined {
  return typeof value === "string" && value.trim() ? value : undefined;
}

function number(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

/**
 * The only stream reducer used by the workbench.  A live row is keyed by its
 * server-assigned message id: text equality is never used for reconciliation.
 */
export function reduceThreadStream(prev: ThreadStreamState, frame: ThreadSseFrame): ThreadStreamState {
  const data = record(frame.data);
  if (frame.event === "text_delta") {
    const id = string(data?.message_id);
    const delta = string(data?.delta);
    if (!id || !delta) return prev;
    const index = prev.messages.findIndex((message) => message.id === id);
    if (index < 0) {
      return { ...prev, messages: [...prev.messages, { id, type: "assistant", text: delta, toolCalls: [] }] };
    }
    const messages = [...prev.messages];
    messages[index] = { ...messages[index], text: messages[index].text + delta };
    return { ...prev, messages };
  }
  if (frame.event === "tool_call_started" || frame.event === "tool_call_finished") {
    const id = string(data?.message_id);
    const callId = string(data?.call_id);
    if (!id || !callId) return prev;
    const index = prev.messages.findIndex((message) => message.id === id);
    const message: LiveThreadMessage = index < 0
      ? { id, type: frame.event === "tool_call_finished" ? "tool_result" : "assistant", text: "", toolCalls: [] }
      : prev.messages[index];
    const toolIndex = message.toolCalls.findIndex((tool) => tool.id === callId);
    const tool: LiveToolCall = {
      id: callId,
      name: string(data?.name) ?? message.toolCalls[toolIndex]?.name ?? "tool",
      status: string(data?.status) ?? (frame.event === "tool_call_started" ? "running" : undefined),
      preview: string(data?.preview) ?? message.toolCalls[toolIndex]?.preview,
    };
    const toolCalls = toolIndex < 0
      ? [...message.toolCalls, tool]
      : message.toolCalls.map((existing, i) => (i === toolIndex ? { ...existing, ...tool } : existing));
    const messages = index < 0
      ? [...prev.messages, { ...message, toolCalls }]
      : prev.messages.map((existing, i) => (i === index ? { ...existing, toolCalls } : existing));
    return { ...prev, messages };
  }
  if (frame.event === "message_committed") {
    const id = string(data?.message_id);
    const position = number(data?.position);
    if (!id || position === undefined) return prev;
    const index = prev.messages.findIndex((message) => message.id === id);
    if (index < 0) return prev;
    const messages = [...prev.messages];
    messages[index] = { ...messages[index], committedPosition: position };
    return { ...prev, messages };
  }
  if (frame.event === "turn_ended") {
    const turnId = string(data?.turn_id) ?? "";
    const status = string(data?.status) ?? "completed";
    const stopReason = string(data?.stop_reason);
    return { ...prev, turnEnds: [...prev.turnEnds, { turnId, status, stopReason }] };
  }
  if (frame.event === "stream_end") return { ...prev, streamEnded: true };
  if (frame.event === "error") return { ...prev, error: string(data?.message) ?? "Stream error" };
  // Keepalive, v1 compatibility events and future frames deliberately do not alter state.
  return prev;
}

function parseFrame(block: string): ThreadSseFrame | null {
  let event = "message";
  const lines: string[] = [];
  for (const line of block.split(/\r?\n/)) {
    if (line.startsWith("event:")) event = line.slice(6).trim();
    if (line.startsWith("data:")) lines.push(line.slice(5).trimStart());
  }
  if (lines.length === 0) return null;
  const raw = lines.join("\n");
  try { return { event, data: JSON.parse(raw) as unknown }; } catch { return { event, data: raw }; }
}

async function readSse(body: ReadableStream<Uint8Array>, onFrame: (frame: ThreadSseFrame) => void): Promise<void> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  const emit = (final = false) => {
    while (true) {
      const match = /\r?\n\r?\n/.exec(buffer);
      if (!match || match.index === undefined) break;
      const frame = parseFrame(buffer.slice(0, match.index));
      buffer = buffer.slice(match.index + match[0].length);
      if (frame) onFrame(frame);
    }
    if (final && buffer.trim()) {
      const frame = parseFrame(buffer);
      if (frame) onFrame(frame);
    }
  };
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    emit();
  }
  buffer += decoder.decode();
  emit(true);
}

function parseMessage(raw: unknown): ThreadV2Message | null {
  const value = record(raw);
  const id = string(value?.id);
  const position = number(value?.position);
  const type = string(value?.type);
  const author = record(value?.author);
  const kind = string(author?.kind);
  const view = record(value?.view);
  const createdAt = string(value?.createdAt);
  if (!id || position === undefined || !createdAt || !view || !kind || !type || !["user", "assistant", "tool_result", "event"].includes(type)) return null;
  return {
    id, position, type: type as ThreadV2Message["type"],
    author: { kind: kind as ThreadV2Message["author"]["kind"], id: string(author?.id) },
    turnId: string(value?.turnId), parentMessageId: string(value?.parentMessageId), toolCallId: string(value?.toolCallId),
    view, status: string(value?.status), redacted: value?.redacted === true,
    publishedAt: string(value?.publishedAt), createdAt, attachments: parseMessageAttachmentsFromApi(value?.attachments),
  };
}

export function parseThreadMessages(json: unknown): ThreadMessagesPage {
  const body = record(json);
  const messages = Array.isArray(body?.messages) ? body.messages.map(parseMessage).filter((m): m is ThreadV2Message => m !== null) : [];
  const authors: Record<string, { email: string }> = {};
  const rawAuthors = record(body?.authors);
  for (const [id, author] of Object.entries(rawAuthors ?? {})) {
    const email = string(record(author)?.email);
    if (email) authors[id] = { email };
  }
  return { messages, hasMore: body?.hasMore === true, authors };
}

export function parseThreadSnapshot(json: unknown): ThreadSnapshot | null {
  const body = record(json); const thread = record(body?.thread); const state = record(body?.state);
  const id = string(thread?.id); const type = string(thread?.type);
  if (!id || !type || !state) return null;
  const rawAsk = record(body?.pendingAsk); const interaction = record(rawAsk?.interaction);
  return {
    thread: { id, type, title: string(thread?.title), name: string(thread?.name), ticketId: string(thread?.ticketId) },
    state: { mode: string(state.mode) ?? "", agentId: string(state.agentId) ?? "", runningTurnId: string(state.runningTurnId) ?? "" },
    pendingAsk: rawAsk && interaction && string(rawAsk.messageId) && string(rawAsk.callId)
      ? { messageId: string(rawAsk.messageId)!, callId: string(rawAsk.callId)!, interaction } : null,
  };
}

export async function getThreadSnapshot(input: RequestBase & { threadId: string }): Promise<ThreadSnapshot> {
  const res = await apiFetch({ ...input, method: "GET", path: `/v2/threads/${encodeURIComponent(input.threadId)}`, withOrgHeader: true });
  if (!res.ok) throw new Error(apiErrorMessage(res));
  const parsed = parseThreadSnapshot(res.json);
  if (!parsed) throw new Error("Invalid /v2 thread response.");
  return parsed;
}

export async function getThreadMessages(input: RequestBase & { threadId: string; before?: number; after?: number; limit?: number }): Promise<ThreadMessagesPage> {
  const query = new URLSearchParams();
  if (input.limit) query.set("limit", String(input.limit));
  if (input.before) query.set("before", String(input.before));
  if (input.after) query.set("after", String(input.after));
  const res = await apiFetch({ ...input, method: "GET", path: `/v2/threads/${encodeURIComponent(input.threadId)}/messages${query.size ? `?${query}` : ""}`, withOrgHeader: true });
  if (!res.ok) throw new Error(apiErrorMessage(res));
  return parseThreadMessages(res.json);
}

type RequestBase = { useProxy: boolean; apiBaseUrl: string; bearerToken: string; organizationId: string };
type StreamResult = { ok: true; status: number } | { ok: false; status: number; message: string };

async function postStream(input: RequestBase & { path: string; body: unknown; signal?: AbortSignal; onFrame: (frame: ThreadSseFrame) => void }): Promise<StreamResult> {
  const headers = new Headers({ Accept: "text/event-stream", "Content-Type": "application/json", "X-Client-Version": "workbench-v2" });
  if (input.bearerToken.trim()) headers.set("Authorization", `Bearer ${input.bearerToken.trim()}`);
  if (input.organizationId.trim()) headers.set("X-Organization-Id", input.organizationId.trim());
  let response: Response;
  try {
    response = await fetch(requestUrl(input.useProxy, input.apiBaseUrl, input.path), { method: "POST", headers, body: JSON.stringify(input.body), signal: input.signal });
  } catch (error) {
    return { ok: false, status: 0, message: error instanceof Error ? error.message : "Network error" };
  }
  if (!response.ok) {
    const text = await response.text(); let json: unknown;
    try { json = text ? JSON.parse(text) as unknown : undefined; } catch { json = undefined; }
    return { ok: false, status: response.status, message: json ? apiErrorMessage({ ok: false, status: response.status, text, json }) : text || `HTTP ${response.status}` };
  }
  if (!response.body) return { ok: false, status: response.status, message: "Empty SSE response body." };
  await readSse(response.body, input.onFrame);
  return { ok: true, status: response.status };
}

export function sendThreadMessage(input: RequestBase & { threadId: string; clientMessageId: string; text: string; attachmentIds?: string[]; model?: string; mode?: "plan" | "default"; signal?: AbortSignal; onFrame: (frame: ThreadSseFrame) => void }): Promise<StreamResult> {
  return postStream({ ...input, path: `/v2/threads/${encodeURIComponent(input.threadId)}/messages`, body: { clientMessageId: input.clientMessageId, text: input.text, attachmentIds: input.attachmentIds, model: input.model, mode: input.mode } });
}

export function answerThreadAsk(input: RequestBase & { threadId: string; messageId: string; callId: string; answer: string; model?: string; signal?: AbortSignal; onFrame: (frame: ThreadSseFrame) => void }): Promise<StreamResult> {
  return postStream({ ...input, path: `/v2/threads/${encodeURIComponent(input.threadId)}/messages/${encodeURIComponent(input.messageId)}/answer`, body: { callId: input.callId, answer: input.answer, model: input.model } });
}

export async function interruptThread(input: RequestBase & { threadId: string }): Promise<StreamResult> {
  const res = await apiFetch({ ...input, method: "POST", path: `/v2/threads/${encodeURIComponent(input.threadId)}/interrupt`, withOrgHeader: true });
  return res.ok ? { ok: true, status: res.status } : { ok: false, status: res.status, message: apiErrorMessage(res) };
}

export function viewText(message: ThreadV2Message): string {
  return string(message.view.text) ?? string(message.view.preview) ?? string(message.view.summary) ?? string(message.view.kind) ?? "";
}

export function viewToolCalls(message: ThreadV2Message): LiveToolCall[] {
  const calls = Array.isArray(message.view.calls) ? message.view.calls : [];
  return calls.flatMap((call) => {
    const item = record(call); const id = string(item?.id); const name = string(item?.name);
    return id && name ? [{ id, name, preview: string(item?.preview) }] : [];
  });
}

export function pendingAskQuestion(ask: PendingThreadAsk): { messageId: string; kind: "confirm" | "choice"; question: string; options: string[]; allowCustom: boolean; toolCallId: string; callId: string } | null {
  const question = string(ask.interaction.question);
  if (!question) return null;
  return { messageId: ask.messageId, kind: ask.interaction.kind === "choice" ? "choice" : "confirm", question, options: Array.isArray(ask.interaction.options) ? ask.interaction.options.filter((option): option is string => typeof option === "string") : [], allowCustom: ask.interaction.allowCustom !== false, toolCallId: ask.callId, callId: ask.callId };
}
