import {
  BROADCAST_KIND_TICKET_JOB_CLAIMED,
  BROADCAST_KIND_TICKET_JOB_FINISHED,
  BROADCAST_KIND_TICKET_JOB_UPDATE,
} from "@/lib/broadcastEvents";
import { ticketJobActionLabel, ticketJobKindLabel } from "@/lib/ticketJobActionLabels";
import type { RunningTicketJob, TicketJobBroadcastEntry } from "@/lib/useTicketJobBroadcastFeed";

type TicketJobBroadcastPanelProps = {
  entries: TicketJobBroadcastEntry[];
  runningJob: RunningTicketJob | null;
  onClear: () => void;
};

function kindBadgeClass(kind: TicketJobBroadcastEntry["kind"]): string {
  switch (kind) {
    case BROADCAST_KIND_TICKET_JOB_CLAIMED:
      return "bg-sky-100 text-sky-900";
    case BROADCAST_KIND_TICKET_JOB_UPDATE:
      return "bg-amber-100 text-amber-900";
    case BROADCAST_KIND_TICKET_JOB_FINISHED:
      return "bg-mint-200 text-mint-900";
    default:
      return "bg-surface-secondary text-ink-secondary";
  }
}

function entryDetail(entry: TicketJobBroadcastEntry): string {
  if (entry.kind === BROADCAST_KIND_TICKET_JOB_UPDATE && entry.action) {
    return ticketJobActionLabel(entry.action);
  }
  if (entry.kind === BROADCAST_KIND_TICKET_JOB_FINISHED && entry.result) {
    return entry.result;
  }
  return "—";
}

export function TicketJobBroadcastPanel({
  entries,
  runningJob,
  onClear,
}: TicketJobBroadcastPanelProps) {
  const summaryLabel = runningJob
    ? `Running job · ${ticketJobKindLabel(runningJob.jobKind)}`
    : entries.length > 0
      ? `Job broadcast log (${entries.length})`
      : "Job broadcast";

  return (
    <section className="wb-card wb-card-pad">
      <details className="wb-details wb-callout wb-callout-pad" open={runningJob != null}>
        <summary className="!text-sm">
          <span>{summaryLabel}</span>
          {runningJob ? (
            <span
              className="ml-2 inline-flex items-center gap-1 rounded-full bg-sky-100 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-sky-900"
              title="Receiving realtime updates"
            >
              <span className="inline-block h-1.5 w-1.5 animate-pulse rounded-full bg-sky-600" aria-hidden />
              Live
            </span>
          ) : null}
        </summary>

        <div className="mt-4 space-y-4">
          {runningJob ? (
            <div className="rounded-lg border border-sky-200/80 bg-sky-50/60 px-3 py-2.5 text-sm">
              <p className="font-medium text-ink-secondary">
                {ticketJobKindLabel(runningJob.jobKind)}
              </p>
              <p className="mt-1 font-mono text-[11px] text-ink-muted">
                job <span className="text-ink-secondary">{runningJob.jobId}</span>
              </p>
              {runningJob.lastAction ? (
                <p className="mt-2 text-xs text-ink-secondary">
                  Latest:{" "}
                  <span className="font-medium">
                    {ticketJobActionLabel(runningJob.lastAction)}
                  </span>
                </p>
              ) : (
                <p className="mt-2 text-xs text-ink-muted">Waiting for updates…</p>
              )}
              {runningJob.lastDetails ? (
                <pre className="mt-2 max-h-32 overflow-auto rounded bg-panel/80 p-2 text-[10px] text-ink-muted">
                  {runningJob.lastDetails}
                </pre>
              ) : null}
            </div>
          ) : (
            <p className="text-sm text-ink-muted">
              No job running. Events appear here when a ticket worker claims a job on this tracker.
            </p>
          )}

          {entries.length > 0 ? (
            <div>
              <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-xs font-semibold uppercase tracking-wider text-ink-muted">
                  Broadcast feed
                </h3>
                <button
                  type="button"
                  onClick={onClear}
                  className="rounded border border-border bg-panel px-2 py-0.5 text-[11px] font-medium text-ink-secondary hover:bg-surface-secondary"
                >
                  Clear
                </button>
              </div>
              <ol className="max-h-72 space-y-2 overflow-y-auto rounded-lg border border-border/60 bg-panel/50 p-2">
                {entries.map((entry) => (
                  <li
                    key={entry.broadcastId || `${entry.receivedAt}-${entry.kind}`}
                    className="rounded-md border border-border/40 bg-panel px-2.5 py-2 text-xs"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <time
                        className="tabular-nums text-ink-muted"
                        dateTime={entry.receivedAt}
                        title={entry.receivedAt}
                      >
                        {new Date(entry.receivedAt).toLocaleTimeString()}
                      </time>
                      <span
                        className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${kindBadgeClass(entry.kind)}`}
                      >
                        {entry.kind.replace("TICKET_JOB_", "")}
                      </span>
                      <span className="text-ink-muted">{ticketJobKindLabel(entry.jobKind)}</span>
                    </div>
                    <p className="mt-1 font-medium text-ink-secondary">{entryDetail(entry)}</p>
                    {entry.details ? (
                      <pre className="mt-0.5 max-h-40 overflow-auto rounded bg-panel/80 p-2 text-[10px] text-ink-muted">
                        {entry.details}
                      </pre>
                    ) : null}
                  </li>
                ))}
              </ol>
            </div>
          ) : null}
        </div>
      </details>
    </section>
  );
}
