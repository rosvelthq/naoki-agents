/**
 * Mirrors `source/service/core/domain/ticket/status.go` validTransitions
 * and `session_transitions.go` SessionAllowedTransitions for INTERACTIVE.
 * Used by the workbench to populate status selects without an extra API call.
 */
export const TICKET_KANBAN_COLUMNS = [
  "BACKLOG",
  "TO_DO",
  "IN_PROGRESS",
  "IN_REVIEW",
  "BLOCKED",
  "DONE",
  "DELIVERED",
  "CANCELLED",
] as const;

const TICKET_STATUSES = TICKET_KANBAN_COLUMNS;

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

/** INTERACTIVE subgraph (D-18, D-26): no BACKLOG/TO_DO/BLOCKED/DELIVERED edges. */
const SESSION_VALID_NEXT: Record<string, readonly string[]> = {
  IN_PROGRESS: ["IN_REVIEW", "DONE", "CANCELLED"],
  IN_REVIEW: ["IN_PROGRESS", "DONE", "CANCELLED"],
  DONE: [],
  CANCELLED: [],
};

/** Human label for kanban column headers (canonical status key). */
export function formatTicketStatusLabel(status: string): string {
  switch (status) {
    case "BACKLOG":
      return "Backlog";
    case "TO_DO":
      return "To do";
    case "IN_PROGRESS":
      return "In progress";
    case "IN_REVIEW":
      return "In review";
    case "BLOCKED":
      return "Blocked";
    case "DONE":
      return "Done";
    case "DELIVERED":
      return "Delivered";
    case "CANCELLED":
      return "Cancelled";
    default:
      return status.replaceAll("_", " ").toLowerCase().replace(/^\w/, (c) => c.toUpperCase());
  }
}

function transitionMap(kind?: string): Record<string, readonly string[]> {
  return kind === "INTERACTIVE" ? SESSION_VALID_NEXT : VALID_NEXT;
}

/** Normalize status strings from the API for display and select values. */
export function canonicalTicketStatus(status: string): string {
  const key = status.trim().toUpperCase();
  if (key in VALID_NEXT || key in SESSION_VALID_NEXT) {
    return key;
  }
  return status.trim();
}

/** Whether the workflow allows moving from one canonical status to another. */
export function canTransitionTicket(fromStatus: string, toStatus: string, kind?: string): boolean {
  const from = canonicalTicketStatus(fromStatus);
  const to = canonicalTicketStatus(toStatus);
  if (from === to) {
    return false;
  }
  const next = transitionMap(kind)[from];
  return next ? next.includes(to) : false;
}

/** Allowed target statuses for a ticket in the given status (excludes current). */
export function allowedTransitionTargets(fromStatus: string, kind?: string): readonly string[] {
  return transitionMap(kind)[canonicalTicketStatus(fromStatus)] ?? [];
}

/** Status values shown in the select: current plus allowed targets (workflow order). */
export function statusSelectOptions(current: string, kind?: string): string[] {
  const raw = current.trim();
  const key = raw.toUpperCase();
  const next = transitionMap(kind)[key];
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
