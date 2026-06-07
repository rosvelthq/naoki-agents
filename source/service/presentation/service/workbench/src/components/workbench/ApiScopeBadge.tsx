import type { RouteScope } from "@/data/routePresets";
import { ROUTE_SCOPE_META } from "@/lib/routeScope";
import { cn } from "@/lib/utils";

type ApiScopeBadgeProps = {
  scope: RouteScope;
  compact?: boolean;
  className?: string;
};

export function ApiScopeBadge({ scope, compact = false, className }: ApiScopeBadgeProps) {
  const meta = ROUTE_SCOPE_META[scope];
  return (
    <span
      title={meta.description}
      className={cn(
        "inline-flex items-center rounded-md border px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase tracking-wide",
        meta.badgeClass,
        className,
      )}
    >
      {compact ? meta.short : meta.label}
    </span>
  );
}
