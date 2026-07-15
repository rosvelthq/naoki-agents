import { describe, expect, it } from "vitest";

import { buildVariableRows, groupVariableEntries, type VariableEntry } from "./types";

function v(
  name: string,
  value_target: string,
  extra: Partial<VariableEntry> = {},
): VariableEntry {
  return { name, value_target, value: "x", sensitive: false, ...extra };
}

describe("groupVariableEntries", () => {
  it("groups a name's targets and separates by repository", () => {
    const groups = groupVariableEntries([
      v("FOO", "development", { repository_id: "r1" }),
      v("FOO", "production", { repository_id: "r1" }),
      v("FOO", "development", { repository_id: "r2" }),
    ]);
    expect(groups).toHaveLength(2);
    const r1 = groups.find((g) => g.repository_id === "r1")!;
    expect(Object.keys(r1.byTarget).sort()).toEqual(["development", "production"]);
  });

  it("ignores unknown value_targets", () => {
    const [g] = groupVariableEntries([v("FOO", "staging"), v("FOO", "development")]);
    expect(Object.keys(g.byTarget)).toEqual(["development"]);
  });
});

describe("buildVariableRows", () => {
  it("clusters targets that share the same value into one row", () => {
    const rows = buildVariableRows(
      [
        v("FOO", "development", { value: "same" }),
        v("FOO", "preview", { value: "same" }),
        v("FOO", "production", { value: "same" }),
      ],
      "all",
    );
    expect(rows).toHaveLength(1);
    expect(rows[0].targets).toEqual(["development", "preview", "production"]);
    expect(rows[0].value).toBe("same");
  });

  // The "ASD → Multiple values" bug: differing values must render as separate,
  // independently editable rows.
  it("splits differing values into separate rows", () => {
    const rows = buildVariableRows(
      [v("ASD", "development", { value: "a" }), v("ASD", "preview", { value: "b" })],
      "all",
    );
    expect(rows).toHaveLength(2);
    expect(rows.map((r) => r.targets)).toEqual([["development"], ["preview"]]);
    expect(rows.map((r) => r.value)).toEqual(["a", "b"]);
  });

  it("clusters the matching pair and splits the odd one out", () => {
    const rows = buildVariableRows(
      [
        v("FOO", "development", { value: "a" }),
        v("FOO", "preview", { value: "a" }),
        v("FOO", "production", { value: "b" }),
      ],
      "all",
    );
    expect(rows).toHaveLength(2);
    expect(rows[0].targets).toEqual(["development", "preview"]);
    expect(rows[0].value).toBe("a");
    expect(rows[1].targets).toEqual(["production"]);
    expect(rows[1].value).toBe("b");
  });

  it("never clusters sensitive targets and masks their value", () => {
    const rows = buildVariableRows(
      [
        v("SECRET", "development", { sensitive: true, value: undefined, reference: "ref-a" }),
        v("SECRET", "preview", { sensitive: true, value: undefined, reference: "ref-b" }),
      ],
      "all",
    );
    expect(rows).toHaveLength(2);
    expect(rows.every((r) => r.sensitive)).toBe(true);
    expect(rows.every((r) => r.value === "")).toBe(true);
  });

  it("filters to a single environment, one row per name (sorted by name)", () => {
    const rows = buildVariableRows(
      [
        v("FOO", "development", { value: "a" }),
        v("FOO", "production", { value: "b" }),
        v("BAR", "development", { value: "c" }),
      ],
      "development",
    );
    // Groups are sorted alphabetically, and production is filtered out.
    expect(rows.map((r) => `${r.name}:${r.value}`)).toEqual(["BAR:c", "FOO:a"]);
    expect(rows.every((r) => r.targets.length === 1)).toBe(true);
  });

  it("produces unique, stable keys per rendered row", () => {
    const rows = buildVariableRows(
      [
        v("FOO", "development", { value: "a" }),
        v("FOO", "preview", { value: "a" }),
        v("FOO", "production", { value: "b" }),
      ],
      "all",
    );
    const keys = rows.map((r) => r.key);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("carries the backing entries for deletion", () => {
    const rows = buildVariableRows(
      [
        v("FOO", "development", { value: "a" }),
        v("FOO", "preview", { value: "a" }),
      ],
      "all",
    );
    expect(rows[0].entries).toHaveLength(2);
    expect(rows[0].entries.map((e) => e.value_target)).toEqual(["development", "preview"]);
  });
});
