import { useEffect, useRef } from "react";
import type { RealtimeChannel } from "@supabase/supabase-js";

import {
  BROADCAST_KIND_TICKET_EVALUATED,
  BROADCAST_KIND_TICKET_EXECUTED,
  parseTrackerTicketJobBroadcast,
  type BroadcastTicketJobEnvelopeData,
} from "@/lib/broadcastEvents";
import { getSupabaseBrowserClient } from "@/lib/supabaseWorkbench";

export type TrackerBroadcastHandler = (
  data: BroadcastTicketJobEnvelopeData,
  broadcastId: string,
  kind: typeof BROADCAST_KIND_TICKET_EVALUATED | typeof BROADCAST_KIND_TICKET_EXECUTED,
) => void;

export type UseTrackerBroadcastChannelOptions = {
  trackerId: string;
  accessToken: string;
  enabled?: boolean;
  onBroadcast: TrackerBroadcastHandler;
};

export function useTrackerBroadcastChannel({
  trackerId,
  accessToken,
  enabled = true,
  onBroadcast,
}: UseTrackerBroadcastChannelOptions): void {
  const onBroadcastRef = useRef(onBroadcast);
  onBroadcastRef.current = onBroadcast;

  useEffect(() => {
    const id = trackerId.trim();
    const token = accessToken.trim();
    if (!enabled || !id || !token) {
      return;
    }

    const supabase = getSupabaseBrowserClient();
    if (!supabase) {
      return;
    }

    let channel: RealtimeChannel | null = null;
    let cancelled = false;

    void (async () => {
      await supabase.realtime.setAuth(token);
      if (cancelled) {
        return;
      }

      const channelName = `tracker:${id}`;
      channel = supabase.channel(channelName, { config: { private: true } });
      if (cancelled) {
        void supabase.removeChannel(channel);
        channel = null;
        return;
      }

      const forward =
        (kind: typeof BROADCAST_KIND_TICKET_EVALUATED | typeof BROADCAST_KIND_TICKET_EXECUTED) => (raw: unknown) => {
          const parsed = parseTrackerTicketJobBroadcast(raw);
          if (parsed) {
            onBroadcastRef.current(parsed.data, parsed.broadcastId, kind);
          }
        };

      channel
        .on("broadcast", { event: BROADCAST_KIND_TICKET_EVALUATED }, forward(BROADCAST_KIND_TICKET_EVALUATED))
        .on("broadcast", { event: BROADCAST_KIND_TICKET_EXECUTED }, forward(BROADCAST_KIND_TICKET_EXECUTED))
        .subscribe();
    })();

    return () => {
      cancelled = true;
      if (channel) {
        void supabase.removeChannel(channel);
      }
    };
  }, [trackerId, accessToken, enabled]);
}
