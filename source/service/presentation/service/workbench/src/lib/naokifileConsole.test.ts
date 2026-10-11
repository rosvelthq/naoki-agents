import { describe, expect, it } from "vitest";

import { evaluationConsoleLines } from "@/lib/naokifileConsole";

const base = {
  id: "e1",
  operation: "BUILD",
  created_at: "2026-07-23T09:00:00Z",
};

describe("evaluationConsoleLines", () => {
  it("reports a queued evaluation as a single pending line", () => {
    const lines = evaluationConsoleLines({ ...base, state: "QUEUED" });
    expect(lines).toHaveLength(1);
    expect(lines[0]?.glyph).toBe("pending");
    expect(lines[0]?.text).toContain("BUILD queued");
  });

  it("marks a running evaluation and carries its phase", () => {
    const lines = evaluationConsoleLines({
      ...base,
      state: "RUNNING",
      phase: "BUILDING",
      started_at: "2026-07-23T09:00:02Z",
    });
    expect(lines.at(-1)?.glyph).toBe("running");
    expect(lines.at(-1)?.text).toContain("BUILDING");
  });

  it("computes elapsed time on the terminal line", () => {
    const lines = evaluationConsoleLines({
      ...base,
      state: "READY",
      started_at: "2026-07-23T09:00:02Z",
      finished_at: "2026-07-23T09:00:09Z",
    });
    const done = lines.at(-1);
    expect(done?.glyph).toBe("ok");
    expect(done?.duration).toBe("7.0s");
  });

  it("surfaces the failure reason instead of a bare state", () => {
    const lines = evaluationConsoleLines({
      ...base,
      state: "FAILED",
      started_at: "2026-07-23T09:00:02Z",
      finished_at: "2026-07-23T09:00:05Z",
      error_code: "BUILD_FAILED",
      error_summary: "missing base image",
    });
    const done = lines.at(-1);
    expect(done?.glyph).toBe("fail");
    expect(done?.text).toContain("BUILD_FAILED: missing base image");
  });

  it("does not invent a timestamp the server never sent", () => {
    const lines = evaluationConsoleLines({ id: "e2", operation: "BUILD", state: "QUEUED" });
    expect(lines[0]?.time).toBe("");
  });
});
