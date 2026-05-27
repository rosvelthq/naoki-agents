import { useEffect, useRef } from "react";
import type { RealtimeChannel } from "@supabase/supabase-js";

import { getSupabaseBrowserClient } from "@/lib/supabaseWorkbench";

export type UseBroadcastChannelOptions = {
  channelName: string;
  accessToken: string;
  enabled?: boolean;
  kinds: readonly string[];
  onBroadcast: (kind: string, payload: unknown) => void;
};

export function useBroadcastChannel({
  channelName,
  accessToken,
  enabled = true,
  kinds,
  onBroadcast,
}: UseBroadcastChannelOptions): void {
  const onBroadcastRef = useRef(onBroadcast);
  onBroadcastRef.current = onBroadcast;

  useEffect(() => {
    const name = channelName.trim();
    const token = accessToken.trim();
    if (!enabled || !name || !token || kinds.length === 0) {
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

      channel = supabase.channel(name, { config: { private: true } });
      if (cancelled) {
        void supabase.removeChannel(channel);
        channel = null;
        return;
      }

      for (const kind of kinds) {
        channel.on("broadcast", { event: kind }, (raw) => {
          onBroadcastRef.current(kind, raw);
        });
      }
      channel.subscribe();
    })();

    return () => {
      cancelled = true;
      if (channel) {
        void supabase.removeChannel(channel);
      }
    };
  }, [channelName, accessToken, enabled, kinds]);
}
