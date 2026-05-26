export const BROADCAST_KIND_TICKET_EVALUATED = "TICKET_EVALUATED";
export const BROADCAST_KIND_TICKET_EXECUTED = "TICKET_EXECUTED";

export type BroadcastTicketJobEnvelopeData = {
  ticket_id: string;
  job_id: string;
};

export type ParsedTrackerBroadcast = {
  broadcastId: string;
  data: BroadcastTicketJobEnvelopeData;
};

/** Parses Supabase broadcast payloads into ticket_id/job_id (+ broadcast id for dedupe). */
export function parseTrackerTicketJobBroadcast(raw: unknown): ParsedTrackerBroadcast | null {
  if (!raw || typeof raw !== "object") {
    return null;
  }
  const o = raw as Record<string, unknown>;

  const fromShape = (
    broadcastId: string,
    dataObj: Record<string, unknown>,
  ): ParsedTrackerBroadcast | null => {
    const ticketId = dataObj.ticket_id;
    const jobId = dataObj.job_id;
    if (typeof ticketId !== "string" || typeof jobId !== "string") {
      return null;
    }
    return { broadcastId, data: { ticket_id: ticketId, job_id: jobId } };
  };

  if (typeof o.id === "string" && o.data !== undefined && typeof o.data === "object" && o.data !== null) {
    return fromShape(o.id, o.data as Record<string, unknown>);
  }

  let inner: Record<string, unknown> = o;
  if (o.data !== undefined && typeof o.data === "object" && o.data !== null) {
    inner = o.data as Record<string, unknown>;
  }

  const broadcastId = typeof inner.id === "string" ? inner.id : "";
  let dataObj = inner;
  if (inner.data !== undefined && typeof inner.data === "object" && inner.data !== null) {
    dataObj = inner.data as Record<string, unknown>;
  }

  return fromShape(broadcastId, dataObj);
}
