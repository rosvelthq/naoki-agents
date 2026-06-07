import { Badge } from "@/components/ui/badge";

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
            <Badge variant="secondary" className="bg-mint-200/90 font-semibold tabular-nums text-mint-900">
              {canon}
            </Badge>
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
      <Badge variant="secondary" className="bg-mint-200/90 text-[11px] font-semibold tabular-nums text-mint-900">
        {canon}
      </Badge>
      {sub !== "—" ? (
        <Badge variant="secondary" className="bg-surface-secondary text-[11px] font-medium text-ink-secondary" title="Sub-status">
          {sub}
        </Badge>
      ) : null}
      {ag !== "—" ? (
        <Badge
          variant="outline"
          className="border-mint-600/25 bg-mint-100 text-[11px] font-medium text-mint-800"
          title="Agentic"
        >
          {ag}
        </Badge>
      ) : null}
    </span>
  );
}
