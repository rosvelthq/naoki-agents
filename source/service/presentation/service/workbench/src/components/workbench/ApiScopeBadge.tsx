import type { RouteScope } from "@/data/routePresets";
import { Badge } from "@/components/ui/badge";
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
    <Badge
      variant="outline"
      title={meta.description}
      className={cn(
        "rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase tracking-wide",
        meta.badgeClass,
        className,
      )}
    >
      {compact ? meta.short : meta.label}
    </Badge>
  );
}
