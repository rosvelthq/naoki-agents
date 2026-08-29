export const BROADCAST_KIND_PROJECT_JOB_CLAIMED = "PROJECT_JOB_CLAIMED";
export const BROADCAST_KIND_PROJECT_JOB_FINISHED = "PROJECT_JOB_FINISHED";

export const BROADCAST_KIND_TICKET_JOB_CLAIMED = "TICKET_JOB_CLAIMED";
export const BROADCAST_KIND_TICKET_JOB_UPDATE = "TICKET_JOB_UPDATE";
export const BROADCAST_KIND_TICKET_JOB_FINISHED = "TICKET_JOB_FINISHED";

export const BROADCAST_KIND_REPOSITORY_LINK_CREATED = "REPOSITORY_LINK_CREATED";
export const BROADCAST_KIND_REPOSITORY_LINK_DELETED = "REPOSITORY_LINK_DELETED";
export const BROADCAST_KIND_TICKET_CREATED = "TICKET_CREATED";
export const BROADCAST_KIND_TICKET_DELETED = "TICKET_DELETED";
export const BROADCAST_KIND_TICKET_STATUS_CHANGED = "TICKET_STATUS_CHANGED";
export const BROADCAST_KIND_TICKET_RELATION_CHANGED = "TICKET_RELATION_CHANGED";
export const BROADCAST_KIND_MESSAGE_UPSERT = "MESSAGE_UPSERT";
export const BROADCAST_KIND_TICKET_EVENT_APPENDED = "TICKET_EVENT_APPENDED";
export const BROADCAST_KIND_ENVIRONMENT_CHANGED = "ENVIRONMENT_CHANGED";

/** camelCase wire payload for ticket job broadcasts (tracker channel). */
export type BroadcastTicketJobEnvelopeData = {
  jobId: string;
  jobKind: string;
  action?: string;
  details?: string;
  result?: string;
};

export type ParsedTrackerBroadcast = {
  broadcastId: string;
  data: BroadcastTicketJobEnvelopeData;
};

export type ParsedBroadcastEnvelope<T> = {
  broadcastId: string;
  kind: string;
  data: T;
};

function unwrapEnvelopeData(raw: unknown): { broadcastId: string; kind: string; data: Record<string, unknown> } | null {
  if (!raw || typeof raw !== "object") {
    return null;
  }
  let o = raw as Record<string, unknown>;

  // Supabase Realtime delivers { type, event, payload, meta? }; our envelope is in payload.
  if (o.payload !== undefined && typeof o.payload === "object" && o.payload !== null) {
    o = o.payload as Record<string, unknown>;
  }

  if (typeof o.id === "string" && o.data !== undefined && typeof o.data === "object" && o.data !== null) {
    const kind = typeof o.kind === "string" ? o.kind : "";
    return { broadcastId: o.id, kind, data: o.data as Record<string, unknown> };
  }

  let inner: Record<string, unknown> = o;
  if (o.data !== undefined && typeof o.data === "object" && o.data !== null) {
    inner = o.data as Record<string, unknown>;
  }

  const broadcastId = typeof inner.id === "string" ? inner.id : "";
  const kind = typeof inner.kind === "string" ? inner.kind : "";
  let dataObj = inner;
  if (inner.data !== undefined && typeof inner.data === "object" && inner.data !== null) {
    dataObj = inner.data as Record<string, unknown>;
  }

  return { broadcastId, kind, data: dataObj };
}

/** Parses ticket-channel job broadcasts (jobId in body; ticket from subscribe topic). */
export function parseTicketJobBroadcast(
  raw: unknown,
  expectedKind?: string,
): ParsedTrackerBroadcast | null {
  const unwrapped = unwrapEnvelopeData(raw);
  if (!unwrapped) {
    return null;
  }
  if (expectedKind && unwrapped.kind !== expectedKind) {
    return null;
  }
  const jobId = unwrapped.data.jobId;
  const jobKind = unwrapped.data.jobKind;
  if (typeof jobId !== "string" || typeof jobKind !== "string") {
    return null;
  }
  const data: BroadcastTicketJobEnvelopeData = { jobId, jobKind };
  if (typeof unwrapped.data.action === "string") {
    data.action = unwrapped.data.action;
  }
  if (typeof unwrapped.data.details === "string") {
    data.details = unwrapped.data.details;
  }
  if (typeof unwrapped.data.result === "string") {
    data.result = unwrapped.data.result;
  }
  return { broadcastId: unwrapped.broadcastId, data };
}

export function parseBroadcastEnvelope<T extends Record<string, unknown>>(
  raw: unknown,
  expectedKind: string,
): ParsedBroadcastEnvelope<T> | null {
  const unwrapped = unwrapEnvelopeData(raw);
  if (!unwrapped || (expectedKind && unwrapped.kind !== expectedKind)) {
    return null;
  }
  return {
    broadcastId: unwrapped.broadcastId,
    kind: unwrapped.kind,
    data: unwrapped.data as T,
  };
}

export type RepositoryLinkBroadcastData = {
  project_id: string;
  repository_id: string;
};

export type TicketCreatedBroadcastData = {
  ticket_id: string;
};

export type TicketDeletedBroadcastData = {
  ticket_id: string;
};

export type TicketStatusChangedBroadcastData = {
  ticket_id: string;
  status: string;
  sub_status: string;
  agentic: string | null;
  assigned_agent_id: string | null;
};

export type TicketRelationChangedBroadcastData = {
  ticket_id: string;
  action: "ADDED" | "REMOVED";
  relation_type: string;
  relation_id: string;
  peer_ticket_id: string;
};

export type MessageUpsertBroadcastData = {
  thread_id: string;
  message_id: string;
  message_author: string;
  message_content: string;
  message_created_at: string;
  parent_message_id?: string;
  agent_id?: string;
  significance?: string;
};

export type TicketEventAppendedBroadcastData = {
  ticket_id: string;
  append_record_id: string;
  event_kind: string;
  status: string;
  job_id?: string;
  created_at: string;
  payload?: unknown;
};

export type EnvironmentChangedBroadcastData = {
  ticket_id: string;
  environment_id: string;
  status: string;
  last_error?: string;
  error_summary?: string;
};
