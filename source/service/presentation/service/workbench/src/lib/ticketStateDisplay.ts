import { canonicalTicketStatus } from "@/lib/ticketWorkflow";

export const EMPTY_TICKET_STATE = "—";

/** Sub-status when it differs from the canonical status (org label or non-builtin). */
export function displaySubStatus(status: string, subStatus?: string): string {
  const sub = (subStatus ?? status).trim();
  if (!sub) {
    return EMPTY_TICKET_STATE;
  }
  if (sub.toUpperCase() === canonicalTicketStatus(status)) {
    return EMPTY_TICKET_STATE;
  }
  return sub;
}

export function displayAgentic(agentic?: string | null): string {
  const s = agentic?.trim();
  if (!s) {
    return EMPTY_TICKET_STATE;
  }
  const labels: Record<string, string> = {
    INDETERMINATED: "Indeterminate",
    APPROVED: "Approved",
    REJECTED: "Rejected",
    MERGE_FAILED: "Merge failed",
    REVIEW_FAILED: "Review failed",
  };
  return labels[s] ?? s;
}
