import type { ChatSseFrame } from "@/lib/chatSse";
import type { StreamToolCall } from "@/lib/chatStreamState";

export type SessionStreamBlock =
  | { id: string; type: "prose"; text: string; at: string }
  | { id: string; type: "tools"; toolCalls: StreamToolCall[]; at: string };

export type SessionStreamState = {
  /** Chronological prose/tool blocks for the live turn. */
  blocks: SessionStreamBlock[];
  /** In-flight assistant text for the current LLM segment. */
  text: string;
  /** Wall clock when the in-flight text segment started (stable while streaming). */
  textAt: string | null;
  error: string | null;
  done: string | null;
};

export const emptySessionStream: SessionStreamState = {
  blocks: [],
  text: "",
  textAt: null,
  error: null,
  done: null,
};

let blockSeq = 0;
function nextBlockID(kind: string): string {
  blockSeq += 1;
  return `${kind}-${blockSeq}`;
}

function record(v: unknown): Record<string, unknown> | null {
  if (!v || typeof v !== "object" || Array.isArray(v)) {
    return null;
  }
  return v as Record<string, unknown>;
}

function commitText(prev: SessionStreamState): SessionStreamState {
  const trimmed = prev.text.trim();
  if (!trimmed) {
    return prev;
  }
  return {
    ...prev,
    blocks: [
      ...prev.blocks,
      {
        id: nextBlockID("prose"),
        type: "prose",
        text: prev.text,
        at: prev.textAt ?? new Date().toISOString(),
      },
    ],
    text: "",
    textAt: null,
  };
}

/** Session stream reducer: interleaved prose ↔ tools (not all prose then all tools). */
export function reduceSessionStream(prev: SessionStreamState, frame: ChatSseFrame): SessionStreamState {
  if (frame.event === "text_delta") {
    const o = record(frame.data);
    const delta = o && typeof o.delta === "string" ? o.delta : "";
    if (!delta) {
      return prev;
    }
    return {
      ...prev,
      text: prev.text + delta,
      textAt: prev.textAt ?? new Date().toISOString(),
    };
  }

  if (frame.event === "tool_call_started") {
    const o = record(frame.data);
    const callId = o && typeof o.call_id === "string" ? o.call_id : "";
    const name = o && typeof o.name === "string" ? o.name : "";
    if (!callId || !name) {
      return prev;
    }
    let next = commitText(prev);
    const tool: StreamToolCall = { callId, name, status: "running" };
    const blocks = [...next.blocks];
    // Upsert by callId — stream may announce the tool early (name known) and
    // re-emit tool_call_started when execution begins with full args.
    for (let bi = 0; bi < blocks.length; bi++) {
      const block = blocks[bi];
      if (block.type !== "tools") {
        continue;
      }
      const idx = block.toolCalls.findIndex((tc) => tc.callId === callId);
      if (idx >= 0) {
        const toolCalls = [...block.toolCalls];
        toolCalls[idx] = { ...toolCalls[idx], name, status: "running" };
        blocks[bi] = { ...block, toolCalls };
        return { ...next, blocks };
      }
    }
    const last = blocks[blocks.length - 1];
    if (last && last.type === "tools") {
      blocks[blocks.length - 1] = {
        ...last,
        toolCalls: [...last.toolCalls, tool],
      };
    } else {
      blocks.push({
        id: nextBlockID("tools"),
        type: "tools",
        toolCalls: [tool],
        at: new Date().toISOString(),
      });
    }
    return { ...next, blocks };
  }

  if (frame.event === "tool_call_finished") {
    const o = record(frame.data);
    const callId = o && typeof o.call_id === "string" ? o.call_id : "";
    if (!callId) {
      return prev;
    }
    return {
      ...prev,
      blocks: prev.blocks.map((block) => {
        if (block.type !== "tools") {
          return block;
        }
        return {
          ...block,
          toolCalls: block.toolCalls.map((tc) =>
            tc.callId === callId
              ? {
                  ...tc,
                  status: o && typeof o.status === "string" ? o.status : tc.status,
                  preview: o && typeof o.preview === "string" ? o.preview : tc.preview,
                }
              : tc,
          ),
        };
      }),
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
    const message = o && typeof o.message === "string" ? o.message : "";
    const next = commitText(prev);
    return {
      ...next,
      done: stopReason,
      error:
        stopReason === "PROVIDER_ERROR" || stopReason === "PERSISTENCE_ERROR"
          ? message ||
            (stopReason === "PROVIDER_ERROR"
              ? "LLM provider error — check model id and API keys, then restart the API."
              : "Persistence error.")
          : prev.error,
      blocks: next.blocks.map((block) => {
        if (block.type !== "tools") {
          return block;
        }
        return {
          ...block,
          toolCalls: block.toolCalls.map((tc) =>
            tc.status === "running" ? { ...tc, status: "done" } : tc,
          ),
        };
      }),
    };
  }

  return prev;
}

export function sessionStreamVisible(stream: SessionStreamState, streaming: boolean): boolean {
  if (streaming) {
    return true;
  }
  return Boolean(stream.blocks.length || stream.text || stream.error);
}

/** True when the stream has assistant content worth sealing before a claimed inbound. */
export function sessionStreamHasContent(stream: SessionStreamState): boolean {
  return stream.blocks.length > 0 || stream.text.trim().length > 0;
}
