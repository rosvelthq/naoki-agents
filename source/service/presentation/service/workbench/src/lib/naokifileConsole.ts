import type { NaokifileEvaluation } from "@/lib/naokifileApi";
import { evaluationFailureNote, isActiveEvaluationState } from "@/lib/naokifileJourney";

export type ConsoleLine = {
  key: string;
  /** Wall-clock HH:MM:SS, empty when the server never reported the timestamp. */
  time: string;
  glyph: "pending" | "running" | "ok" | "fail" | "info";
  text: string;
  /** Right-aligned elapsed, e.g. "7.1s". Empty when not measurable. */
  duration: string;
};

function clockOf(iso: string | null | undefined): string {
  if (!iso) return "";
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return "";
  return at.toLocaleTimeString(undefined, { hour12: false });
}

function elapsed(from: string | null | undefined, to: string | null | undefined): string {
  if (!from || !to) return "";
  const a = new Date(from).getTime();
  const b = new Date(to).getTime();
  if (Number.isNaN(a) || Number.isNaN(b) || b < a) return "";
  const seconds = (b - a) / 1000;
  return seconds >= 60 ? `${Math.floor(seconds / 60)}m ${Math.round(seconds % 60)}s` : `${seconds.toFixed(1)}s`;
}

/**
 * Turns one evaluation into console lines.
 *
 * Every line is backed by a persisted field. The build does not stream
 * per-step output today — only the lifecycle timestamps and, on failure, a
 * capped log tail — so this reports transitions rather than inventing steps.
 */
export function evaluationConsoleLines(evaluation: NaokifileEvaluation): ConsoleLine[] {
  const lines: ConsoleLine[] = [];
  const id = evaluation.id;
  const op = evaluation.operation || "EVALUATION";

  lines.push({
    key: `${id}:queued`,
    time: clockOf(evaluation.created_at),
    glyph: "pending",
    text: `${op} queued`,
    duration: elapsed(evaluation.created_at, evaluation.started_at),
  });

  if (evaluation.started_at) {
    lines.push({
      key: `${id}:running`,
      time: clockOf(evaluation.started_at),
      glyph: isActiveEvaluationState(evaluation.state) ? "running" : "info",
      text: evaluation.phase ? `${op} running · ${evaluation.phase}` : `${op} running`,
      duration: elapsed(evaluation.started_at, evaluation.finished_at),
    });
  }

  const failure = evaluationFailureNote(evaluation);
  if (evaluation.finished_at) {
    lines.push({
      key: `${id}:done`,
      time: clockOf(evaluation.finished_at),
      glyph: failure ? "fail" : "ok",
      text: failure ? `${op} ${evaluation.state} · ${failure}` : `${op} ${evaluation.state}`,
      duration: elapsed(evaluation.started_at ?? evaluation.created_at, evaluation.finished_at),
    });
  } else if (!isActiveEvaluationState(evaluation.state) && evaluation.state) {
    lines.push({
      key: `${id}:state`,
      time: "",
      glyph: failure ? "fail" : "info",
      text: failure ? `${op} ${evaluation.state} · ${failure}` : `${op} ${evaluation.state}`,
      duration: "",
    });
  }

  return lines;
}

/** Splits a captured log tail into displayable lines, dropping trailing blanks. */
export function logTailLines(tail: string): string[] {
  return tail.replace(/\s+$/, "").split("\n");
}
