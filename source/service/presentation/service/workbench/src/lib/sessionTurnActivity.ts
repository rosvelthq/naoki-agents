/** Live-turn status phases (internal); the chip only shows the elapsed clock. */
export type SessionTurnActivityPhase =
  | "thinking"
  | "tool"
  | "queued_next"
  | "checking_queue"
  | "workspace"
  | "remote";

/** Elapsed turn clock for the activity chip — `0:12`, `3:28`, … */
export function formatElapsedClock(elapsedSec: number): string {
  const s = Math.max(0, Math.floor(elapsedSec));
  const m = Math.floor(s / 60);
  const r = s % 60;
  return `${m}:${r.toString().padStart(2, "0")}`;
}

/** Chip label: timer only (phase is tracked separately for future use). */
export function formatSessionTurnActivity(
  _phase: SessionTurnActivityPhase,
  elapsedSec: number,
  _toolName = "",
): string {
  return formatElapsedClock(elapsedSec);
}
