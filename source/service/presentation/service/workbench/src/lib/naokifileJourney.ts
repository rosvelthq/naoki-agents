import type { NaokifileSnapshot, NaokifileValidation } from "@/lib/naokifileApi";

export type LabNextStep =
  | { kind: "create_or_edit"; title: string; detail: string }
  | { kind: "fix_diagnostics"; title: string; detail: string }
  | { kind: "save_draft"; title: string; detail: string }
  | { kind: "evaluate"; title: string; detail: string }
  | { kind: "promote"; title: string; detail: string }
  | { kind: "idle"; title: string; detail: string };

/**
 * Mirrors naokifile.EvaluationState.IsActive in the domain. AWAITING_* count as
 * active: they are blocked on the user, not finished, and polling must continue.
 */
const ACTIVE_EVALUATION_STATES = new Set([
  "QUEUED",
  "RUNNING",
  "CANCEL_REQUESTED",
  "AWAITING_APPROVAL",
  "AWAITING_CONFIGURATION",
]);

export function isActiveEvaluationState(state: string | undefined): boolean {
  return ACTIVE_EVALUATION_STATES.has((state ?? "").trim().toUpperCase());
}

/** States where the evaluation is stalled waiting on a human decision. */
export function evaluationWaitingOnUser(state: string | undefined): string | null {
  switch ((state ?? "").trim().toUpperCase()) {
    case "AWAITING_CONFIGURATION":
      return "Waiting on you: configure the required project variables, then re-run.";
    case "AWAITING_APPROVAL":
      return "Waiting on you: this evaluation needs approval before it continues.";
    default:
      return null;
  }
}

/** One-line failure reason for the console, empty when the evaluation is fine. */
export function evaluationFailureNote(evaluation: {
  state?: string;
  error_code?: string;
  error_summary?: string;
}): string | null {
  const state = (evaluation.state ?? "").trim().toUpperCase();
  if (state !== "FAILED" && state !== "UNWORKABLE") return null;
  const summary = evaluation.error_summary?.trim();
  const code = evaluation.error_code?.trim();
  if (summary && code) return `${code}: ${summary}`;
  return summary || code || `${state} (no detail reported)`;
}

export function sourceKindLabel(snapshot: NaokifileSnapshot | null): string {
  const kind = snapshot?.effective?.source_kind;
  if (kind === "LAB_DRAFT" || kind === "DRAFT") return "Lab draft";
  if (kind === "REPO_BLOB") return "Repository file";
  if (kind === "AI_PROPOSAL") return "AI proposal";
  if (kind === "TICKET_PROPOSAL") return "Ticket proposal";
  if (snapshot?.head?.revision_id) return "Lab draft";
  if (snapshot?.effective?.authored_content) return "Loaded content";
  return "No file yet";
}

export function requiredActionLabel(action: string | undefined): string {
  switch (action) {
    case "CREATE_DRAFT":
      return "Create a Lab draft to start editing and evaluating.";
    case "FIX_DIAGNOSTICS":
      return "Fix diagnostics, then save a valid draft.";
    case "EVALUATE":
      return "Run Build (and Smoke if configured) on the saved draft.";
    case "CONFIGURE_VARIABLES":
      return "Configure required project variables, then re-evaluate.";
    case "NONE":
      return "Draft is ready for review or promotion.";
    default:
      return action ? action.replaceAll("_", " ") : "Review the current NAOKIFILE.";
  }
}

export function deriveNextStep(input: {
  snapshot: NaokifileSnapshot | null;
  dirty: boolean;
  validation: NaokifileValidation | null;
  canWrite: boolean;
  canEvaluate: boolean;
  canPromote: boolean;
}): LabNextStep {
  const { snapshot, dirty, validation, canWrite, canEvaluate, canPromote } = input;
  const readiness = snapshot?.readiness?.overall ?? "MISSING";
  const hasHead = Boolean(snapshot?.head?.revision_id);
  const hasContent = Boolean((snapshot?.effective?.authored_content ?? "").trim() || dirty);

  if (!hasContent || readiness === "MISSING") {
    return {
      kind: "create_or_edit",
      title: "Start with a draft",
      detail: "Seed or paste a NAOKIFILE, validate, then save. Evaluate needs a saved draft head.",
    };
  }
  if (dirty && validation && !validation.valid) {
    return {
      kind: "fix_diagnostics",
      title: "Fix diagnostics",
      detail: "Invalid YAML stays local until it validates. Save is blocked on purpose.",
    };
  }
  if (dirty && validation?.valid && canWrite) {
    return {
      kind: "save_draft",
      title: "Save draft",
      detail: "Content is valid. Save creates/updates the Lab head so Evaluate can run.",
    };
  }
  if (dirty && !validation) {
    return {
      kind: "create_or_edit",
      title: "Validate changes",
      detail: "Validate (or Cmd/Ctrl+S) before saving. Autosave never runs on invalid content.",
    };
  }
  if (hasHead && !dirty && canEvaluate && readiness !== "READY") {
    return {
      kind: "evaluate",
      title: "Evaluate the saved draft",
      detail: "Build (and Smoke when CHECK exists) runs against the saved head — not unsaved editor text.",
    };
  }
  if (canPromote || readiness === "READY") {
    return {
      kind: "promote",
      title: "Promote when ready",
      detail: "Open a pull request from the Lab head. Lab never merges.",
    };
  }
  return {
    kind: "idle",
    title: "Review",
    detail: requiredActionLabel(snapshot?.readiness?.required_action),
  };
}

export function saveBlockedReason(input: {
  dirty: boolean;
  validation: NaokifileValidation | null;
  canWrite: boolean;
}): string | null {
  if (!input.canWrite) return "Missing naokifile.write permission.";
  if (!input.dirty) return "No unsaved changes.";
  if (!input.validation) return "Validate first (Cmd/Ctrl+S).";
  if (!input.validation.valid) return "Fix diagnostics before saving.";
  return null;
}

/** What the document would need for an operation to make sense at all. */
const OPERATION_REQUIREMENT: Record<string, string> = {
  SMOKE: "This document defines no CHECK workflow, so there is nothing to verify.",
  RUN: "This document defines no RUN script.",
  BUILD_SERVE: "This document needs both a BUILD and a START script to serve.",
};

/**
 * Why an operation cannot be started right now.
 *
 * `declared` is what the saved document supports; `runnable` is what the
 * evaluation pipeline can actually execute. They differ today, and the gap is
 * reported rather than hidden — a button that enqueues a job the worker will
 * not honour is worse than a disabled one.
 */
export function operationBlockedReason(input: {
  operation: string;
  dirty: boolean;
  headRevisionId?: string;
  canEvaluate: boolean;
  declared: string[];
  runnable: string[];
}): string | null {
  if (!input.canEvaluate) return "Missing naokifile.evaluate permission.";
  if (!input.headRevisionId) return "Save a draft first — Evaluate runs on the Lab head, not the editor buffer.";
  if (input.dirty) return "Save or discard local edits before evaluating.";
  if (!input.declared.includes(input.operation)) {
    return OPERATION_REQUIREMENT[input.operation] ?? "This operation is not available for the current document.";
  }
  if (!input.runnable.includes(input.operation)) {
    return `${input.operation} is declared but the evaluation pipeline does not execute it yet.`;
  }
  return null;
}

export function evaluateBlockedReason(input: {
  dirty: boolean;
  headRevisionId?: string;
  canEvaluate: boolean;
  operationAvailable: boolean;
}): string | null {
  if (!input.canEvaluate) return "Missing naokifile.evaluate permission.";
  if (!input.headRevisionId) return "Save a draft first — Evaluate runs on the Lab head, not the editor buffer.";
  if (input.dirty) return "Save or discard local edits before evaluating.";
  if (!input.operationAvailable) return "This operation is not available for the current document.";
  return null;
}

export const EMPTY_NAOKIFILE_STARTER = `COMPILER: "1.0"
TAG: lab-draft

IMAGE:
  NAME: app
  BASE: alpine:3.20
  WORKDIR: /app
  BUILD:
    - RUN: echo "replace with real build steps"

WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: true
    RUN:
      - RUN: echo "replace with runtime command"
`;
