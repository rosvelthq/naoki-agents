import { describe, expect, it } from "vitest";
import { emptyThreadStream, reduceThreadStream } from "./threadV2";

describe("reduceThreadStream", () => {
  it("deduplicates live rows by message_id, not their text", () => {
    let state = reduceThreadStream(emptyThreadStream, { event: "text_delta", data: { message_id: "a", delta: "same" } });
    state = reduceThreadStream(state, { event: "text_delta", data: { message_id: "b", delta: "same" } });
    state = reduceThreadStream(state, { event: "text_delta", data: { message_id: "a", delta: "!" } });
    expect(state.messages).toEqual([
      expect.objectContaining({ id: "a", text: "same!" }),
      expect.objectContaining({ id: "b", text: "same" }),
    ]);
  });

  it("keeps every turn end until the single stream end", () => {
    let state = reduceThreadStream(emptyThreadStream, { event: "turn_ended", data: { turn_id: "one", status: "completed" } });
    state = reduceThreadStream(state, { event: "turn_ended", data: { turn_id: "two", status: "interrupted", stop_reason: "requested" } });
    state = reduceThreadStream(state, { event: "stream_end", data: {} });
    expect(state.turnEnds).toEqual([
      { turnId: "one", status: "completed", stopReason: undefined },
      { turnId: "two", status: "interrupted", stopReason: "requested" },
    ]);
    expect(state.streamEnded).toBe(true);
  });

  it("ignores unknown frames", () => {
    expect(reduceThreadStream(emptyThreadStream, { event: "future_frame", data: { x: 1 } })).toBe(emptyThreadStream);
  });

  it("reconciles a live bubble when its message is committed", () => {
    let state = reduceThreadStream(emptyThreadStream, { event: "text_delta", data: { message_id: "assistant-1", delta: "hello" } });
    state = reduceThreadStream(state, { event: "message_committed", data: { message_id: "assistant-1", position: 12 } });
    expect(state.messages).toEqual([expect.objectContaining({ id: "assistant-1", text: "hello", committedPosition: 12 })]);
  });
});
