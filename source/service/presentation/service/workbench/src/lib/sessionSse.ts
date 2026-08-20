import { requestUrl } from "@/lib/api";
import type { ChatSseFrame } from "@/lib/chatSse";

export type SendSessionMessageInput = {
  useProxy: boolean;
  apiBaseUrl: string;
  ticketId: string;
  bearerToken: string;
  organizationId: string;
  content: string;
  attachmentIds?: string[];
  model?: string;
  signal?: AbortSignal;
  onFrame: (frame: ChatSseFrame) => void;
};

export type AnswerSessionAskInput = {
  useProxy: boolean;
  apiBaseUrl: string;
  ticketId: string;
  bearerToken: string;
  organizationId: string;
  answer: string;
  toolCallId?: string;
  model?: string;
  signal?: AbortSignal;
  onFrame: (frame: ChatSseFrame) => void;
};

export type SendSessionMessageResult =
  | { ok: true }
  | { ok: false; status: number; message: string };

function parseSseBlock(block: string): ChatSseFrame | null {
  let event = "message";
  const dataLines: string[] = [];
  for (const line of block.split(/\r?\n/)) {
    if (line.startsWith("event:")) {
      event = line.slice(6).trim();
      continue;
    }
    if (line.startsWith("data:")) {
      dataLines.push(line.slice(5).trimStart());
    }
  }
  if (dataLines.length === 0) {
    return null;
  }
  const raw = dataLines.join("\n");
  try {
    return { event, data: JSON.parse(raw) as unknown };
  } catch {
    return { event, data: raw };
  }
}

async function consumeSseStream(
  body: ReadableStream<Uint8Array>,
  onFrame: (frame: ChatSseFrame) => void,
): Promise<void> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";

  while (true) {
    const { done, value } = await reader.read();
    if (done) {
      break;
    }
    buffer += decoder.decode(value, { stream: true });
    while (true) {
      const lf = buffer.indexOf("\n\n");
      const crlf = buffer.indexOf("\r\n\r\n");
      let splitAt = -1;
      let sepLen = 2;
      if (lf >= 0 && (crlf < 0 || lf < crlf)) {
        splitAt = lf;
      } else if (crlf >= 0) {
        splitAt = crlf;
        sepLen = 4;
      } else {
        break;
      }
      const block = buffer.slice(0, splitAt);
      buffer = buffer.slice(splitAt + sepLen);
      const frame = parseSseBlock(block);
      if (frame) {
        onFrame(frame);
      }
    }
  }
}

export async function sendSessionMessage(input: SendSessionMessageInput): Promise<SendSessionMessageResult> {
  return postSessionSse({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/messages`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    body: {
      content: input.content,
      model: input.model,
      attachmentIds: input.attachmentIds?.length ? input.attachmentIds : undefined,
    },
    signal: input.signal,
    onFrame: input.onFrame,
  });
}

export async function answerSessionAsk(input: AnswerSessionAskInput): Promise<SendSessionMessageResult> {
  const body: { answer: string; toolCallId?: string; model?: string } = {
    answer: input.answer,
  };
  if (input.toolCallId) {
    body.toolCallId = input.toolCallId;
  }
  if (input.model) {
    body.model = input.model;
  }
  return postSessionSse({
    useProxy: input.useProxy,
    apiBaseUrl: input.apiBaseUrl,
    path: `/v1/sessions/${encodeURIComponent(input.ticketId)}/answer`,
    bearerToken: input.bearerToken,
    organizationId: input.organizationId,
    body,
    signal: input.signal,
    onFrame: input.onFrame,
  });
}

async function postSessionSse(input: {
  useProxy: boolean;
  apiBaseUrl: string;
  path: string;
  bearerToken: string;
  organizationId: string;
  body: unknown;
  signal?: AbortSignal;
  onFrame: (frame: ChatSseFrame) => void;
}): Promise<SendSessionMessageResult> {
  const url = requestUrl(input.useProxy, input.apiBaseUrl, input.path);
  const headers: Record<string, string> = {
    Accept: "text/event-stream",
    "Content-Type": "application/json",
    Authorization: `Bearer ${input.bearerToken}`,
    "X-Organization-Id": input.organizationId,
  };
  const res = await fetch(url, {
    method: "POST",
    headers,
    body: JSON.stringify(input.body),
    signal: input.signal,
  });
  if (!res.ok) {
    let message = `HTTP ${res.status}`;
    try {
      const text = await res.text();
      message = text || message;
      try {
        const parsed = JSON.parse(text) as { error?: string; message?: string };
        if (typeof parsed.error === "string") message = parsed.error;
        else if (typeof parsed.message === "string") message = parsed.message;
      } catch {
        /* keep text */
      }
    } catch {
      /* keep default */
    }
    return { ok: false, status: res.status, message };
  }
  if (!res.body) {
    return { ok: false, status: res.status, message: "empty SSE body" };
  }
  await consumeSseStream(res.body, input.onFrame);
  return { ok: true };
}
