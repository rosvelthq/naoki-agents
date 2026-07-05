import { useCallback, useEffect, useRef, useState } from "react";

import type { Chunk, TicketEventRow } from "@/app/types";
import { TicketEventBody } from "@/app/TicketEventBody";
import { Callout } from "@/components/workbench/Callout";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import {
  BROADCAST_KIND_TICKET_EVENT_APPENDED,
  type TicketEventAppendedBroadcastData,
} from "@/lib/broadcastEvents";
import { isSupabaseRealtimeConfigured } from "@/lib/supabaseWorkbench";
import { useTicketBroadcastChannel } from "@/lib/useTicketBroadcastChannel";
import {
  ticketEventKindLabel,
  ticketEventStatusBadgeClass,
} from "@/lib/ticketEventDisplay";

const EVENTS_LIMIT = 200;

type Props = {
  ticketId: string;
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

function formatWhen(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return iso;
  }
  return d.toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

function parseTicketEvent(raw: unknown): TicketEventRow | null {
  if (!raw || typeof raw !== "object") {
    return null;
  }
  const o = raw as Record<string, unknown>;
  const id = typeof o.id === "string" ? o.id : "";
  if (!id.trim()) {
    return null;
  }
  const kind = typeof o.kind === "string" ? o.kind : "";
  const status = typeof o.status === "string" ? o.status : "";
  const createdAt =
    typeof o.createdAt === "string"
      ? o.createdAt
      : typeof o.created_at === "string"
        ? o.created_at
        : "";
  if (!kind || !status || !createdAt) {
    return null;
  }
  const ticketId =
    typeof o.ticketId === "string"
      ? o.ticketId
      : typeof o.ticket_id === "string"
        ? o.ticket_id
        : undefined;
  const jobIdRaw = o.jobId ?? o.job_id;
  const jobId =
    typeof jobIdRaw === "string" && jobIdRaw.trim() !== "" ? jobIdRaw : null;
  const payload = o.payload;
  return {
    id,
    ticketId,
    jobId,
    kind,
    status,
    payload,
    createdAt,
  };
}

function isEventChunk(json: unknown): json is Chunk<TicketEventRow> {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) {
    return false;
  }
  return o.items.every((item) => parseTicketEvent(item) !== null);
}

function mergeEvents(prev: TicketEventRow[], incoming: TicketEventRow[]): TicketEventRow[] {
  const byId = new Map<string, TicketEventRow>();
  for (const event of [...prev, ...incoming]) {
    const existing = byId.get(event.id);
    if (!existing) {
      byId.set(event.id, event);
      continue;
    }
    const nextHasPayload = event.payload !== undefined && event.payload !== null;
    const existingHasPayload = existing.payload !== undefined && existing.payload !== null;
    if (nextHasPayload && !existingHasPayload) {
      byId.set(event.id, event);
      continue;
    }
    if (new Date(event.createdAt).getTime() >= new Date(existing.createdAt).getTime()) {
      byId.set(event.id, nextHasPayload ? event : { ...existing, ...event, payload: existing.payload });
    }
  }
  return [...byId.values()].sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
  );
}

function eventFromBroadcast(data: TicketEventAppendedBroadcastData): TicketEventRow {
  const jobId = typeof data.job_id === "string" && data.job_id.trim() !== "" ? data.job_id : null;
  return {
    id: data.append_record_id,
    ticketId: data.ticket_id,
    jobId,
    kind: data.event_kind,
    status: data.status,
    payload: data.payload,
    createdAt: data.created_at,
  };
}

export function TicketEventsSection({
  ticketId,
  useProxy,
  apiBaseUrl,
  bearerToken,
  organizationId,
}: Props) {
  const [events, setEvents] = useState<TicketEventRow[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [livePulse, setLivePulse] = useState(false);
  const pulseTimerRef = useRef<number | null>(null);

  const authed = bearerToken.trim() !== "" && organizationId.trim() !== "";
  const canLoad = authed && ticketId.trim() !== "";
  const realtimeEnabled = canLoad && isSupabaseRealtimeConfigured();

  const markLive = useCallback(() => {
    setLivePulse(true);
    if (pulseTimerRef.current !== null) {
      window.clearTimeout(pulseTimerRef.current);
    }
    pulseTimerRef.current = window.setTimeout(() => {
      setLivePulse(false);
      pulseTimerRef.current = null;
    }, 8_000);
  }, []);

  useEffect(() => {
    return () => {
      if (pulseTimerRef.current !== null) {
        window.clearTimeout(pulseTimerRef.current);
      }
    };
  }, []);

  const loadEvents = useCallback(
    async (opts?: { silent?: boolean }) => {
      const silent = opts?.silent === true;
      if (!canLoad) {
        setEvents([]);
        setLoading(false);
        setError(null);
        return;
      }
      if (!silent) {
        setLoading(true);
      }
      setError(null);

      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: `/v1/tickets/${encodeURIComponent(ticketId)}/events?limit=${EVENTS_LIMIT}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });

      if (!silent) {
        setLoading(false);
      }

      if (!res.ok) {
        setError(apiErrorMessage(res));
        return;
      }

      if (!isEventChunk(res.json)) {
        setError("Unexpected ticket events response.");
        return;
      }

      const parsed = res.json.items
        .map((item) => parseTicketEvent(item))
        .filter((item): item is TicketEventRow => item !== null);

      setEvents((prev) => mergeEvents(prev, parsed));
    },
    [apiBaseUrl, bearerToken, canLoad, organizationId, ticketId, useProxy],
  );

  useEffect(() => {
    void loadEvents();
  }, [loadEvents]);

  useTicketBroadcastChannel({
    ticketId,
    accessToken: bearerToken,
    enabled: canLoad,
    onBroadcast: (kind, data) => {
      if (kind !== BROADCAST_KIND_TICKET_EVENT_APPENDED) {
        return;
      }
      const appended = data as TicketEventAppendedBroadcastData;
      setEvents((prev) => mergeEvents(prev, [eventFromBroadcast(appended)]));
      markLive();
    },
  });

  const totalLabel =
    events.length === 0
      ? "No events yet"
      : `${events.length} event${events.length === 1 ? "" : "s"}`;

  return (
    <GuidedSection
      title="Activity"
      description="Append-only ticket events (evaluation, execution, moves, …)"
      divided
      actions={
        <div className="flex items-center gap-2">
          {livePulse ? (
            <span
              className="inline-flex items-center gap-1 rounded-full bg-sky-100 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-sky-900"
              title="New event received"
            >
              <span className="inline-block h-1.5 w-1.5 animate-pulse rounded-full bg-sky-600" aria-hidden />
              Live
            </span>
          ) : realtimeEnabled ? (
            <span
              className="text-[10px] font-medium uppercase tracking-wide text-ink-muted"
              title="Subscribed to ticket realtime channel"
            >
              Realtime
            </span>
          ) : null}
          <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void loadEvents()} />
        </div>
      }
    >
      {!canLoad ? (
        <p className="text-sm text-ink-muted">Sign in and set organization id to load events.</p>
      ) : null}

      {canLoad && !realtimeEnabled ? (
        <Callout tone="warning" title="Live updates unavailable">
          Set <code className="rounded bg-amber-100/80 px-1">VITE_SUPABASE_URL</code> and{" "}
          <code className="rounded bg-amber-100/80 px-1">VITE_SUPABASE_PUBLISHABLE_KEY</code> (or run{" "}
          <code className="rounded bg-amber-100/80 px-1">go run -C scripts/service/workbench .</code>) so
          Activity can subscribe to ticket broadcasts. Use Refresh until then.
        </Callout>
      ) : null}

      {error ? (
        <p className="text-sm text-red-800" role="alert">
          {error}
        </p>
      ) : null}

      {canLoad && !loading && !error && events.length === 0 ? (
        <p className="text-sm text-ink-muted">{totalLabel}.</p>
      ) : null}

      {events.length > 0 ? (
        <ol className="divide-y divide-border/40 rounded-lg border border-border/60 bg-panel/40">
          {events.map((event) => (
              <li key={event.id} className="px-3 py-3 first:rounded-t-lg last:rounded-b-lg">
                <div className="flex flex-wrap items-center gap-2">
                  <time
                    className="text-xs tabular-nums text-ink-muted"
                    dateTime={event.createdAt}
                    title={event.createdAt}
                  >
                    {formatWhen(event.createdAt)}
                  </time>
                  <span className="rounded bg-surface-secondary px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-ink-secondary">
                    {ticketEventKindLabel(event.kind)}
                  </span>
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${ticketEventStatusBadgeClass(event.status)}`}
                  >
                    {event.status}
                  </span>
                </div>
                <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-[10px] text-ink-muted">
                  <span title={event.id}>id {event.id.slice(0, 8)}…</span>
                  {event.jobId ? <span title={event.jobId}>job {event.jobId.slice(0, 8)}…</span> : null}
                </div>
                <TicketEventBody event={event} />
              </li>
            ))}
        </ol>
      ) : null}
    </GuidedSection>
  );
}
