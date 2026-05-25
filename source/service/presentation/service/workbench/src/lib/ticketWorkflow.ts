/**
 * Mirrors `source/service/core/domain/ticket/status.go` validTransitions.
 * Used by the workbench to populate status selects without an extra API call.
 */
const TICKET_STATUSES = [
  "BACKLOG",
  "TO_DO",
  "IN_PROGRESS",
  "IN_REVIEW",
  "BLOCKED",
  "DONE",
  "DELIVERED",
  "CANCELLED",
] as const;

const VALID_NEXT: Record<string, readonly string[]> = {
  BACKLOG: ["TO_DO", "CANCELLED"],
  TO_DO: ["IN_PROGRESS", "BLOCKED", "CANCELLED"],
  IN_PROGRESS: ["IN_REVIEW", "BLOCKED", "CANCELLED", "TO_DO"],
  IN_REVIEW: ["IN_PROGRESS", "DONE", "BLOCKED", "CANCELLED"],
  BLOCKED: ["TO_DO"],
  DONE: ["DELIVERED"],
  DELIVERED: [],
  CANCELLED: ["TO_DO"],
};

/** Normalize status strings from the API for display and select values. */
export function canonicalTicketStatus(status: string): string {
  const key = status.trim().toUpperCase();
  if (key in VALID_NEXT) {
    return key;
  }
  return status.trim();
}

/** Status values shown in the select: current plus allowed targets (workflow order). */
export function statusSelectOptions(current: string): string[] {
  const raw = current.trim();
  const key = raw.toUpperCase();
  const next = VALID_NEXT[key];
  if (!next) {
    const out = new Set<string>();
    if (raw) {
      out.add(raw);
    }
    for (const s of TICKET_STATUSES) {
      out.add(s);
    }
    return Array.from(out);
  }
  const out: string[] = [key];
  for (const n of next) {
    if (!out.includes(n)) {
      out.push(n);
    }
  }
  return out;
}
