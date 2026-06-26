import type { ChatSseFrame } from "@/lib/chatSse";

export type StreamToolCall = {
  callId: string;
  name: string;
  status?: string;
  preview?: string;
};

export type ChatStreamState = {
  /** In-flight assistant segment (cleared when a tool call starts — prior text is persisted). */
  text: string;
  toolCalls: StreamToolCall[];
  error: string | null;
  done: string | null;
};

export const emptyChatStream: ChatStreamState = {
  text: "",
  toolCalls: [],
  error: null,
  done: null,
};

function record(v: unknown): Record<string, unknown> | null {
  if (!v || typeof v !== "object" || Array.isArray(v)) {
    return null;
  }
  return v as Record<string, unknown>;
}

/** Apply one SSE frame. `text_delta` deltas are incremental; text resets on `tool_call_started`. */
export function reduceChatStream(prev: ChatStreamState, frame: ChatSseFrame): ChatStreamState {
  if (frame.event === "text_delta") {
    const o = record(frame.data);
    const delta = o && typeof o.delta === "string" ? o.delta : "";
    if (!delta) {
      return prev;
    }
    return { ...prev, text: prev.text + delta };
  }

  if (frame.event === "tool_call_started") {
    const o = record(frame.data);
    const callId = o && typeof o.call_id === "string" ? o.call_id : "";
    const name = o && typeof o.name === "string" ? o.name : "";
    if (!callId || !name) {
      return prev;
    }
    return {
      ...prev,
      text: "",
      toolCalls: [...prev.toolCalls, { callId, name, status: "running" }],
    };
  }

  if (frame.event === "tool_call_finished") {
    const o = record(frame.data);
    const callId = o && typeof o.call_id === "string" ? o.call_id : "";
    if (!callId) {
      return prev;
    }
    return {
      ...prev,
      toolCalls: prev.toolCalls.map((tc) =>
        tc.callId === callId
          ? {
              ...tc,
              status: o && typeof o.status === "string" ? o.status : tc.status,
              preview: o && typeof o.preview === "string" ? o.preview : tc.preview,
            }
          : tc,
      ),
    };
  }

  if (frame.event === "error") {
    const o = record(frame.data);
    const message = o && typeof o.message === "string" ? o.message : "Stream error";
    return { ...prev, error: message };
  }

  if (frame.event === "done") {
    const o = record(frame.data);
    const stopReason = o && typeof o.stop_reason === "string" ? o.stop_reason : "done";
    return {
      ...prev,
      done: stopReason,
      error:
        stopReason === "PROVIDER_ERROR"
          ? "LLM provider error — check model id and API keys, then restart the API."
          : prev.error,
    };
  }

  return prev;
}

export function streamBubbleVisible(stream: ChatStreamState, streaming: boolean): boolean {
  if (streaming) {
    return true;
  }
  return Boolean(stream.text || stream.toolCalls.length > 0 || stream.error);
}
