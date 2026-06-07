import { Link } from "react-router-dom";

import { ApiScopeBadge } from "@/components/workbench/ApiScopeBadge";
import type { RoutePreset } from "@/data/routePresets";

type RoutePresetRowProps = {
  preset: RoutePreset;
};

export function RoutePresetRow({ preset }: RoutePresetRowProps) {
  const shortLabel = preset.label.split(" — ").slice(1).join(" — ") || preset.label;

  return (
    <li>
      <Link
        to={`/playground?preset=${encodeURIComponent(preset.id)}`}
        className="flex flex-col gap-2 py-3 transition-colors hover:bg-mint-50/50 sm:flex-row sm:items-center sm:justify-between"
      >
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-mono text-xs font-semibold text-primary">{preset.method}</span>
            <ApiScopeBadge scope={preset.scope} compact />
            <span className="text-sm font-medium text-ink">{shortLabel}</span>
          </div>
          <div className="truncate font-mono text-xs text-ink-muted">{preset.path}</div>
        </div>
        <span className="shrink-0 text-xs font-medium text-primary">Open in playground →</span>
      </Link>
    </li>
  );
}
