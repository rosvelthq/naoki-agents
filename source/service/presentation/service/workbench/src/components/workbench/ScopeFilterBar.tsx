import { cn } from "@/lib/utils";
import type { ScopeFilter } from "@/lib/routePresetCatalog";
import { ROUTE_SCOPE_META } from "@/lib/routeScope";
import type { RouteScope } from "@/data/routePresets";

type ScopeFilterBarProps = {
  value: ScopeFilter;
  onChange: (scope: ScopeFilter) => void;
  counts: Record<RouteScope, number> & { all: number };
  className?: string;
};

const FILTERS: ScopeFilter[] = ["all", "public", "bearer", "org"];

export function ScopeFilterBar({ value, onChange, counts, className }: ScopeFilterBarProps) {
  return (
    <div className={cn("flex flex-wrap gap-2", className)} role="tablist" aria-label="Filter by auth scope">
      {FILTERS.map((scope) => {
        const active = value === scope;
        const label =
          scope === "all" ? "All" : ROUTE_SCOPE_META[scope as RouteScope]?.short ?? scope;
        const count = counts[scope];
        return (
          <button
            key={scope}
            type="button"
            role="tab"
            aria-selected={active}
            className={cn(
              "rounded-lg border px-3 py-1.5 text-sm font-medium transition-colors",
              active
                ? "border-mint-400 bg-mint-100 text-mint-900"
                : "border-border bg-panel text-ink-secondary hover:bg-mint-50",
            )}
            onClick={() => onChange(scope)}
          >
            {label}
            <span className="ml-1.5 font-normal text-ink-muted">({count})</span>
          </button>
        );
      })}
    </div>
  );
}
