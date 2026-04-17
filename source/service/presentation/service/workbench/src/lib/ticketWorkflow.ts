/**
 * Mirrors `source/service/core/domain/ticket/status.go` validTransitions.
 * Used by the workbench to populate status selects without an extra API call.
 */
const TICKET_STATUSES = [
  "BACKLOG",
  "TODO",
  "DOING",
  "REVIEWING",
  "BLOCKED",
  "DONE",
  "CANCELLED",
] as const;

const VALID_NEXT: Record<string, readonly string[]> = {
  BACKLOG: ["TODO", "CANCELLED"],
  TODO: ["DOING", "BLOCKED", "CANCELLED"],
  DOING: ["REVIEWING", "BLOCKED", "CANCELLED", "TODO"],
  REVIEWING: ["DOING", "DONE", "BLOCKED", "CANCELLED"],
  BLOCKED: ["TODO"],
  DONE: [],
  CANCELLED: ["TODO"],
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
