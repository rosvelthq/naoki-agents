import { describe, expect, it } from "vitest";

import { naokifileDiffLines, naokifileNormalizedPatch } from "./naokifileDiff";
import {
  deriveNextStep,
  evaluateBlockedReason,
  evaluationFailureNote,
  evaluationWaitingOnUser,
  isActiveEvaluationState,
  operationBlockedReason,
  saveBlockedReason,
} from "./naokifileJourney";

describe("naokifileDiff", () => {
  it("builds line-oriented added/removed hunks", () => {
    const lines = naokifileDiffLines("a\nb\n", "a\nc\n");
    expect(lines.some((line) => line.kind === "removed" && line.text === "b")).toBe(true);
    expect(lines.some((line) => line.kind === "added" && line.text === "c")).toBe(true);
    expect(naokifileNormalizedPatch("same", "same")).toBe("");
  });
});

describe("naokifileJourney", () => {
  it("asks for draft when missing", () => {
    const step = deriveNextStep({
      snapshot: {
        project_id: "p",
        repository_id: "r",
        readiness: { overall: "MISSING", required_action: "CREATE_DRAFT" },
        capabilities: { can_write: true, can_evaluate: true },
      },
      dirty: false,
      validation: null,
      canWrite: true,
      canEvaluate: true,
      canPromote: false,
    });
    expect(step.kind).toBe("create_or_edit");
  });

  it("blocks evaluate without head", () => {
    expect(
      evaluateBlockedReason({
        dirty: false,
        canEvaluate: true,
        operationAvailable: true,
      }),
    ).toMatch(/Save a draft/);
  });

  it("blocks save until validated", () => {
    expect(saveBlockedReason({ dirty: true, validation: null, canWrite: true })).toMatch(/Validate/);
  });
});

describe("evaluation state classification", () => {
  it("treats AWAITING_* as active so polling keeps running", () => {
    expect(isActiveEvaluationState("AWAITING_CONFIGURATION")).toBe(true);
    expect(isActiveEvaluationState("AWAITING_APPROVAL")).toBe(true);
    expect(isActiveEvaluationState("QUEUED")).toBe(true);
    expect(isActiveEvaluationState("running")).toBe(true);
    expect(isActiveEvaluationState("CANCEL_REQUESTED")).toBe(true);
  });

  it("treats terminal states as inactive", () => {
    for (const state of ["READY", "FAILED", "UNWORKABLE", "CANCELLED", "STALE", undefined]) {
      expect(isActiveEvaluationState(state)).toBe(false);
    }
  });

  it("explains what the user must do while awaiting", () => {
    expect(evaluationWaitingOnUser("AWAITING_CONFIGURATION")).toMatch(/variables/);
    expect(evaluationWaitingOnUser("AWAITING_APPROVAL")).toMatch(/approval/);
    expect(evaluationWaitingOnUser("RUNNING")).toBeNull();
  });

  it("surfaces failure code and summary, and never invents one", () => {
    expect(evaluationFailureNote({ state: "FAILED", error_code: "BUILD", error_summary: "no base image" }))
      .toBe("BUILD: no base image");
    expect(evaluationFailureNote({ state: "UNWORKABLE", error_summary: "missing CHECK" })).toBe("missing CHECK");
    expect(evaluationFailureNote({ state: "FAILED" })).toMatch(/no detail reported/);
    expect(evaluationFailureNote({ state: "READY" })).toBeNull();
  });
});

describe("operationBlockedReason", () => {
  const ready = {
    dirty: false,
    headRevisionId: "rev-1",
    canEvaluate: true,
    declared: ["BUILD", "SMOKE"],
    runnable: ["BUILD"],
  };

  it("allows an operation the pipeline can execute", () => {
    expect(operationBlockedReason({ ...ready, operation: "BUILD" })).toBeNull();
  });

  it("explains what the document lacks, not a generic refusal", () => {
    const reason = operationBlockedReason({ ...ready, operation: "RUN" });
    expect(reason).toContain("RUN script");
  });

  it("distinguishes declared-but-unimplemented from undeclared", () => {
    const reason = operationBlockedReason({ ...ready, operation: "SMOKE" });
    expect(reason).toContain("does not execute it yet");
  });

  it("blocks on unsaved edits before anything else about the document", () => {
    expect(operationBlockedReason({ ...ready, dirty: true, operation: "BUILD" })).toContain("Save or discard");
  });

  it("blocks without the evaluate permission", () => {
    expect(operationBlockedReason({ ...ready, canEvaluate: false, operation: "BUILD" })).toContain("permission");
  });
});
