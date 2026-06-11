/** Mirrors `source/service/core/domain/ticketevent/event.go` kinds. */
export const TICKET_EVENT_KINDS = [
  "EVALUATED",
  "EXECUTED",
  "DECOMPOSED",
  "REVIEWED",
  "MOVED",
  "OUTBOUND_PING",
  "DEPENDENCY_HINT",
] as const;

export const TICKET_EVENT_STATUSES = ["SUCCEEDED", "FAILED", "INFO"] as const;

const KIND_LABELS: Record<string, string> = {
  EVALUATED: "Evaluation",
  EXECUTED: "Execution",
  DECOMPOSED: "Decomposition",
  REVIEWED: "Code review",
  MOVED: "Status move",
  OUTBOUND_PING: "Outbound",
  DEPENDENCY_HINT: "Dependency hint",
};

export function ticketEventKindLabel(kind: string): string {
  return KIND_LABELS[kind] ?? kind;
}

export function ticketEventStatusBadgeClass(status: string): string {
  switch (status) {
    case "SUCCEEDED":
      return "bg-mint-200 text-mint-900";
    case "FAILED":
      return "bg-red-100 text-red-900";
    case "INFO":
      return "bg-sky-100 text-sky-900";
    default:
      return "bg-surface-secondary text-ink-secondary";
  }
}
