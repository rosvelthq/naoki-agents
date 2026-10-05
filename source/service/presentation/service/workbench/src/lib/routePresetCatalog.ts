import type { RoutePreset, RouteScope } from "@/data/routePresets";
import { ROUTE_PRESETS } from "@/data/routePresets";

/** Baseline preset count — bump when adding routes to routes.go + routePresets.ts together. */
export const ROUTE_PRESET_BASELINE = 80;

export type ScopeFilter = RouteScope | "all";

export function countPresetsByScope(): Record<RouteScope, number> {
  const counts: Record<RouteScope, number> = { public: 0, bearer: 0, org: 0 };
  for (const preset of ROUTE_PRESETS) {
    counts[preset.scope] += 1;
  }
  return counts;
}

export function filterPresets(
  presets: RoutePreset[],
  options: { query: string; scope: ScopeFilter },
): RoutePreset[] {
  const q = options.query.trim().toLowerCase();
  return presets.filter((p) => {
    if (options.scope !== "all" && p.scope !== options.scope) {
      return false;
    }
    if (!q) {
      return true;
    }
    return (
      p.label.toLowerCase().includes(q) ||
      p.path.toLowerCase().includes(q) ||
      p.method.toLowerCase().includes(q) ||
      p.scope.includes(q)
    );
  });
}

export function presetCoverageHint(total: number): string | null {
  if (total >= ROUTE_PRESET_BASELINE) {
    return null;
  }
  return `Workbench lists ${total} presets; baseline target is ${ROUTE_PRESET_BASELINE}. Add missing entries in routePresets.ts when routes.go grows.`;
}
