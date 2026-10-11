import { describe, expect, it } from "vitest";

import { naokifileDiffRows } from "@/lib/naokifileDiff";

describe("naokifileDiffRows", () => {
  it("marks identical documents as all unchanged", () => {
    const rows = naokifileDiffRows("A\nB\n", "A\nB\n");
    expect(rows.every((row) => row.marker === "=")).toBe(true);
    expect(rows.map((row) => row.left)).toEqual(["A", "B"]);
  });

  it("pairs an edited line into one replacement row", () => {
    const rows = naokifileDiffRows("FROM a\nRUN x\n", "FROM b\nRUN x\n");
    const replaced = rows.filter((row) => row.marker === "~");
    expect(replaced).toHaveLength(1);
    expect(replaced[0]?.left).toBe("FROM a");
    expect(replaced[0]?.right).toBe("FROM b");
  });

  it("keeps line numbers independent per side", () => {
    const rows = naokifileDiffRows("A\nB\nC\n", "A\nC\n");
    const removed = rows.find((row) => row.marker === "-");
    expect(removed?.left).toBe("B");
    expect(removed?.rightNo).toBeNull();
    const lastSame = [...rows].reverse().find((row) => row.marker === "=" && row.left === "C");
    expect(lastSame?.leftNo).toBe(3);
    expect(lastSame?.rightNo).toBe(2);
  });

  it("reports pure additions with no left side", () => {
    const rows = naokifileDiffRows("", "NEW\n");
    const added = rows.filter((row) => row.marker === "+");
    expect(added.length).toBeGreaterThan(0);
    expect(added[0]?.left).toBeNull();
    expect(added[0]?.right).toBe("NEW");
  });
});
