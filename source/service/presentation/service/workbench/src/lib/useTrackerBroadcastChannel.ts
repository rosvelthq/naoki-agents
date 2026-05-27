import {
  BROADCAST_KIND_TICKET_CREATED,
  BROADCAST_KIND_TICKET_DELETED,
  BROADCAST_KIND_TICKET_RELATION_CHANGED,
  BROADCAST_KIND_TICKET_STATUS_CHANGED,
  parseBroadcastEnvelope,
  type TicketCreatedBroadcastData,
  type TicketDeletedBroadcastData,
  type TicketRelationChangedBroadcastData,
  type TicketStatusChangedBroadcastData,
} from "@/lib/broadcastEvents";
import { useBroadcastChannel } from "@/lib/useBroadcastChannel";

export type TrackerBroadcastHandler = (
  kind: string,
  data:
    | TicketCreatedBroadcastData
    | TicketDeletedBroadcastData
    | TicketStatusChangedBroadcastData
    | TicketRelationChangedBroadcastData,
  broadcastId: string,
) => void;

export type UseTrackerBroadcastChannelOptions = {
  trackerId: string;
  accessToken: string;
  enabled?: boolean;
  onBroadcast: TrackerBroadcastHandler;
};

const TRACKER_BROADCAST_KINDS = [
  BROADCAST_KIND_TICKET_CREATED,
  BROADCAST_KIND_TICKET_DELETED,
  BROADCAST_KIND_TICKET_STATUS_CHANGED,
  BROADCAST_KIND_TICKET_RELATION_CHANGED,
] as const;

export function useTrackerBroadcastChannel({
  trackerId,
  accessToken,
  enabled = true,
  onBroadcast,
}: UseTrackerBroadcastChannelOptions): void {
  useBroadcastChannel({
    channelName: `tracker:${trackerId.trim()}`,
    accessToken,
    enabled,
    kinds: TRACKER_BROADCAST_KINDS,
    onBroadcast: (kind, raw) => {
      if (kind === BROADCAST_KIND_TICKET_CREATED) {
        const parsed = parseBroadcastEnvelope<TicketCreatedBroadcastData>(raw, kind);
        if (parsed) {
          onBroadcast(kind, parsed.data, parsed.broadcastId);
        }
        return;
      }
      if (kind === BROADCAST_KIND_TICKET_DELETED) {
        const parsed = parseBroadcastEnvelope<TicketDeletedBroadcastData>(raw, kind);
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
      if (kind === BROADCAST_KIND_TICKET_RELATION_CHANGED) {
        const parsed = parseBroadcastEnvelope<TicketRelationChangedBroadcastData>(raw, kind);
        if (parsed) {
          onBroadcast(kind, parsed.data, parsed.broadcastId);
        }
      }
    },
  });
}
