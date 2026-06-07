import type { RouteScope } from "@/data/routePresets";

export type RouteScopeMeta = {
  label: string;
  short: string;
  description: string;
  badgeClass: string;
};

export const ROUTE_SCOPE_META: Record<RouteScope, RouteScopeMeta> = {
  public: {
    label: "Public",
    short: "Public",
    description: "No Authorization header required.",
    badgeClass: "border-slate-200 bg-slate-50 text-slate-700",
  },
  bearer: {
    label: "Bearer auth",
    short: "Bearer",
    description: "Requires Authorization: Bearer <access token>.",
    badgeClass: "border-sky-200 bg-sky-50 text-sky-900",
  },
  org: {
    label: "Org-scoped",
    short: "Org",
    description: "Requires Bearer token and X-Organization-Id.",
    badgeClass: "border-amber-200 bg-amber-50 text-amber-950",
  },
};

export function presetGroupLabel(label: string): string {
  const part = label.split(" — ")[0];
  return part ?? label;
}
