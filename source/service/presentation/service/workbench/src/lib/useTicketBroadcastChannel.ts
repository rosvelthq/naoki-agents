import {
  BROADCAST_KIND_ENVIRONMENT_CHANGED,
  BROADCAST_KIND_MESSAGE_UPSERT,
  BROADCAST_KIND_TICKET_EVENT_APPENDED,
  BROADCAST_KIND_TICKET_JOB_CLAIMED,
  BROADCAST_KIND_TICKET_JOB_FINISHED,
  BROADCAST_KIND_TICKET_JOB_UPDATE,
  BROADCAST_KIND_TICKET_STATUS_CHANGED,
  parseBroadcastEnvelope,
  parseTicketJobBroadcast,
  type BroadcastTicketJobEnvelopeData,
  type EnvironmentChangedBroadcastData,
  type MessageUpsertBroadcastData,
  type TicketEventAppendedBroadcastData,
  type TicketStatusChangedBroadcastData,
} from "@/lib/broadcastEvents";
import { useBroadcastChannel } from "@/lib/useBroadcastChannel";

export type TicketBroadcastHandler = (
  kind:
    | typeof BROADCAST_KIND_TICKET_STATUS_CHANGED
    | typeof BROADCAST_KIND_MESSAGE_UPSERT
    | typeof BROADCAST_KIND_TICKET_EVENT_APPENDED
    | typeof BROADCAST_KIND_TICKET_JOB_CLAIMED
    | typeof BROADCAST_KIND_TICKET_JOB_UPDATE
    | typeof BROADCAST_KIND_TICKET_JOB_FINISHED
    | typeof BROADCAST_KIND_ENVIRONMENT_CHANGED,
  data:
    | BroadcastTicketJobEnvelopeData
    | TicketStatusChangedBroadcastData
    | MessageUpsertBroadcastData
    | TicketEventAppendedBroadcastData
    | EnvironmentChangedBroadcastData,
  broadcastId: string,
) => void;

export type UseTicketBroadcastChannelOptions = {
  ticketId: string;
  accessToken: string;
  enabled?: boolean;
  onBroadcast: TicketBroadcastHandler;
};

const TICKET_BROADCAST_KINDS = [
  BROADCAST_KIND_TICKET_STATUS_CHANGED,
  BROADCAST_KIND_MESSAGE_UPSERT,
  BROADCAST_KIND_TICKET_EVENT_APPENDED,
  BROADCAST_KIND_TICKET_JOB_CLAIMED,
  BROADCAST_KIND_TICKET_JOB_UPDATE,
  BROADCAST_KIND_TICKET_JOB_FINISHED,
  BROADCAST_KIND_ENVIRONMENT_CHANGED,
] as const;

export function useTicketBroadcastChannel({
  ticketId,
  accessToken,
  enabled = true,
  onBroadcast,
}: UseTicketBroadcastChannelOptions): void {
  useBroadcastChannel({
    channelName: `ticket:${ticketId.trim()}`,
    accessToken,
    enabled,
    kinds: TICKET_BROADCAST_KINDS,
    onBroadcast: (kind, raw) => {
      if (
        kind === BROADCAST_KIND_TICKET_JOB_CLAIMED ||
        kind === BROADCAST_KIND_TICKET_JOB_UPDATE ||
        kind === BROADCAST_KIND_TICKET_JOB_FINISHED
      ) {
        const parsed = parseTicketJobBroadcast(raw, kind);
        if (parsed) {
          onBroadcast(kind, parsed.data, parsed.broadcastId);
        }
        return;
      }
      if (kind === BROADCAST_KIND_TICKET_STATUS_CHANGED) {
        const parsed = parseBroadcastEnvelope<TicketStatusChangedBroadcastData>(raw, kind);
        if (parsed) {
          onBroadcast(kind, parsed.data, parsed.broadcastId);
        }
        return;
      }
      if (kind === BROADCAST_KIND_MESSAGE_UPSERT) {
        const parsed = parseBroadcastEnvelope<MessageUpsertBroadcastData>(raw, kind);
        if (parsed) {
          onBroadcast(kind, parsed.data, parsed.broadcastId);
        }
        return;
      }
      if (kind === BROADCAST_KIND_TICKET_EVENT_APPENDED) {
        const parsed = parseBroadcastEnvelope<TicketEventAppendedBroadcastData>(raw, kind);
        if (parsed) {
          onBroadcast(kind, parsed.data, parsed.broadcastId);
        }
        return;
      }
      if (kind === BROADCAST_KIND_ENVIRONMENT_CHANGED) {
        const parsed = parseBroadcastEnvelope<EnvironmentChangedBroadcastData>(raw, kind);
        if (parsed) {
          onBroadcast(kind, parsed.data, parsed.broadcastId);
        }
      }
    },
  });
}
