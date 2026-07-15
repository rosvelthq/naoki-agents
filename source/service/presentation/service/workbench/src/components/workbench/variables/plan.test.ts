import { describe, expect, it } from "vitest";

import { planVariableWrites } from "./plan";
import type { VariableEntry, VariableFormState } from "./types";

function form(overrides: Partial<VariableFormState>): VariableFormState {
  return {
    name: "FOO",
    value: "v",
    valueTargets: ["development"],
    sensitive: false,
    managedTargets: [],
    ...overrides,
  };
}

function row(name: string, value_target: string, value = "x"): VariableEntry {
  return { name, value_target, value, sensitive: false };
}

describe("planVariableWrites", () => {
  it("adds a brand-new variable: puts, no deletes", () => {
    const plan = planVariableWrites(
      form({ name: "NEW", value: "b", valueTargets: ["production"], managedTargets: [] }),
      [],
    );
    expect(plan.puts).toEqual(["production"]);
    expect(plan.deletes).toEqual([]);
    expect(plan.error).toBeUndefined();
  });

  // The reported bug: adding a colliding name at a *different* target must
  // extend, never overwrite/delete the existing target.
  it("adds a colliding name at a new target without deleting the existing one", () => {
    const plan = planVariableWrites(
      form({ name: "FOO", value: "b", valueTargets: ["production"], managedTargets: [] }),
      [row("FOO", "development", "a")],
    );
    expect(plan.puts).toEqual(["production"]);
    expect(plan.deletes).toEqual([]);
  });

  it("edit (all envs): unchecking a managed target deletes only it", () => {
    const plan = planVariableWrites(
      form({
        value: "v2",
        valueTargets: ["development", "production"],
        managedTargets: ["development", "preview", "production"],
      }),
      [row("FOO", "development"), row("FOO", "preview"), row("FOO", "production")],
    );
    expect(plan.puts).toEqual(["development", "production"]);
    expect(plan.deletes).toEqual(["preview"]);
  });

  // Editing one value cluster must never touch the same name's other clusters.
  it("edit of a single cluster leaves the name's other targets untouched", () => {
    const plan = planVariableWrites(
      form({ value: "a2", valueTargets: ["development"], managedTargets: ["development"] }),
      [row("FOO", "development", "a"), row("FOO", "production", "b")],
    );
    expect(plan.puts).toEqual(["development"]);
    expect(plan.deletes).toEqual([]);
  });

  it("removes a target with a blank value (no PUT, delete only)", () => {
    const plan = planVariableWrites(
      form({
        value: "",
        valueTargets: ["development"],
        managedTargets: ["development", "preview"],
      }),
      [row("FOO", "development"), row("FOO", "preview")],
    );
    expect(plan.puts).toEqual([]);
    expect(plan.deletes).toEqual(["preview"]);
    expect(plan.error).toBeUndefined();
  });

  it("errors when a new target is introduced with no value", () => {
    const plan = planVariableWrites(
      form({ value: "", valueTargets: ["development", "production"], managedTargets: ["development"] }),
      [row("FOO", "development")],
    );
    expect(plan.error).toMatch(/value is required/i);
    expect(plan.puts).toEqual([]);
    expect(plan.deletes).toEqual([]);
  });

  it("never deletes an unchecked target that was not managed", () => {
    const plan = planVariableWrites(
      form({ value: "v", valueTargets: ["development"], managedTargets: ["development"] }),
      [row("FOO", "development"), row("FOO", "preview"), row("FOO", "production")],
    );
    expect(plan.deletes).toEqual([]);
  });

  it("ignores rows belonging to other variable names", () => {
    const plan = planVariableWrites(
      form({
        name: "FOO",
        value: "",
        valueTargets: ["development"],
        managedTargets: ["development", "preview"],
      }),
      [row("FOO", "development"), row("FOO", "preview"), row("BAR", "development")],
    );
    expect(plan.deletes).toEqual(["preview"]);
  });

  it("trims the name before matching existing rows", () => {
    const plan = planVariableWrites(
      form({
        name: "  FOO  ",
        value: "",
        valueTargets: ["development"],
        managedTargets: ["development", "preview"],
      }),
      [row("FOO", "development"), row("FOO", "preview")],
    );
    expect(plan.deletes).toEqual(["preview"]);
  });
});
