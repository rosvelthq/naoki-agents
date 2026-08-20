import { apiErrorMessage, requestUrl } from "@/lib/api";

export type ChatSseFrame = {
  event: string;
  data: unknown;
};

export type SendChatMessageInput = {
  useProxy: boolean;
  apiBaseUrl: string;
  conversationId: string;
  bearerToken: string;
  organizationId: string;
  content: string;
  attachmentIds?: string[];
  model?: string;
  mode?: string;
  signal?: AbortSignal;
  onFrame: (frame: ChatSseFrame) => void;
};

export type SendChatMessageResult =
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

  buffer += decoder.decode();
  if (buffer.trim() !== "") {
    const frame = parseSseBlock(buffer);
    if (frame) {
      onFrame(frame);
    }
  }
}

/** POST send with SSE framing over fetch (not EventSource). */
export async function sendChatMessage(input: SendChatMessageInput): Promise<SendChatMessageResult> {
  const url = requestUrl(
    input.useProxy,
    input.apiBaseUrl,
    `/v1/chat/conversations/${encodeURIComponent(input.conversationId)}/messages`,
  );
  const headers = new Headers({
    Accept: "text/event-stream",
    "Content-Type": "application/json",
    Authorization: `Bearer ${input.bearerToken.trim()}`,
    "X-Organization-Id": input.organizationId.trim(),
  });
  const body: Record<string, unknown> = { content: input.content };
  if (input.model?.trim()) {
    body.model = input.model.trim();
  }
  if (input.mode?.trim()) {
    body.mode = input.mode.trim();
  }
  if (input.attachmentIds?.length) {
    body.attachmentIds = input.attachmentIds;
  }

  const res = await fetch(url, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
    signal: input.signal,
  });

  if (!res.ok) {
    const text = await res.text();
    let json: unknown;
    try {
      json = text ? (JSON.parse(text) as unknown) : undefined;
    } catch {
      json = undefined;
    }
    const message =
      json !== undefined
        ? apiErrorMessage({ ok: false, status: res.status, text, json })
        : text || `HTTP ${res.status}`;
    return { ok: false, status: res.status, message };
  }

  if (!res.body) {
    return { ok: false, status: res.status, message: "Response body is empty." };
  }

  await consumeSseStream(res.body, input.onFrame);
  return { ok: true };
}
