import { displayAgentic, displaySubStatus } from "@/lib/ticketStateDisplay";
import { canonicalTicketStatus } from "@/lib/ticketWorkflow";

type Props = {
  status: string;
  subStatus?: string;
  agentic?: string | null;
  /** "compact" = single line; "stack" = labeled rows (detail sidebar). */
  layout?: "compact" | "stack";
};

export function TicketStateBadge({ status, subStatus, agentic, layout = "compact" }: Props) {
  const canon = canonicalTicketStatus(status);
  const sub = displaySubStatus(status, subStatus);
  const ag = displayAgentic(agentic);

  if (layout === "stack") {
    return (
      <dl className="space-y-2 text-xs">
        <div>
          <dt className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">Status</dt>
          <dd className="mt-0.5">
            <span className="rounded bg-mint-200/90 px-1.5 py-0.5 font-semibold tabular-nums text-mint-900">
              {canon}
            </span>
          </dd>
        </div>
        <div>
          <dt className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">Sub-status</dt>
          <dd className="mt-0.5 font-medium text-ink-secondary">{sub}</dd>
        </div>
        <div>
          <dt className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">Agentic</dt>
          <dd className="mt-0.5 font-medium text-ink-secondary">{ag}</dd>
        </div>
      </dl>
    );
  }

  return (
    <span className="inline-flex flex-wrap items-center gap-1">
      <span className="rounded bg-mint-200/90 px-1.5 py-0.5 text-[11px] font-semibold tabular-nums text-mint-900">
        {canon}
      </span>
      {sub !== "—" ? (
        <span
          className="rounded bg-surface-secondary px-1.5 py-0.5 text-[11px] font-medium text-ink-secondary"
          title="Sub-status"
        >
          {sub}
        </span>
      ) : null}
      {ag !== "—" ? (
        <span
          className="rounded border border-mint-600/25 bg-mint-100 px-1.5 py-0.5 text-[11px] font-medium text-mint-800"
          title="Agentic"
        >
          {ag}
        </span>
      ) : null}
    </span>
  );
}
