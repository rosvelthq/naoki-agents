import { useMemo, useState } from "react";

import { ApiScopeBadge } from "@/components/workbench/ApiScopeBadge";
import { WbInput } from "@/components/workbench/FormField";
import { ROUTE_PRESETS, type RoutePreset } from "@/data/routePresets";
import { presetGroupLabel } from "@/lib/routeScope";
import { cn } from "@/lib/utils";

type PresetListProps = {
  activePresetId?: string;
  onSelect: (preset: RoutePreset) => void;
};

export function PresetList({ activePresetId, onSelect }: PresetListProps) {
  const [filter, setFilter] = useState("");

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) {
      return ROUTE_PRESETS;
    }
    return ROUTE_PRESETS.filter(
      (p) =>
        p.label.toLowerCase().includes(q) ||
        p.path.toLowerCase().includes(q) ||
        p.method.toLowerCase().includes(q) ||
        p.scope.includes(q),
    );
  }, [filter]);

  const grouped = useMemo(() => {
    const m = new Map<string, RoutePreset[]>();
    for (const p of filtered) {
      const g = presetGroupLabel(p.label);
      const list = m.get(g) ?? [];
      list.push(p);
      m.set(g, list);
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [filtered]);

  return (
    <section className="flex w-full shrink-0 flex-col gap-3 lg:max-w-sm">
      <div className="flex items-baseline justify-between gap-2">
        <h3 className="text-sm font-semibold text-ink-secondary">Route presets</h3>
        <span className="text-xs text-ink-muted">{filtered.length} routes</span>
      </div>
      <WbInput
        type="search"
        placeholder="Filter by name, path, scope…"
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
        aria-label="Filter route presets"
      />
      <div className="wb-panel max-h-[70vh] space-y-4 overflow-y-auto p-3 sm:p-4">
        {grouped.length === 0 ? (
          <p className="px-1 text-sm text-ink-muted">No routes match your filter.</p>
        ) : null}
        {grouped.map(([group, presets]) => (
          <div key={group}>
            <div className="mb-2 text-xs font-semibold uppercase tracking-wide text-ink-muted">
              {group}
            </div>
            <ul className="space-y-1">
              {presets.map((p) => {
                const active = activePresetId === p.id;
                return (
                  <li key={p.id}>
                    <button
                      type="button"
                      onClick={() => onSelect(p)}
                      className={cn(
                        "w-full rounded-lg px-2 py-2 text-left transition-colors",
                        active
                          ? "bg-mint-100 text-mint-900 shadow-sm"
                          : "text-ink-secondary hover:bg-surface-secondary",
                      )}
                    >
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-mono text-xs font-semibold text-primary">{p.method}</span>
                        <ApiScopeBadge scope={p.scope} compact />
                      </div>
                      <div className="mt-0.5 text-sm">{p.label.split(" — ").slice(1).join(" — ") || p.label}</div>
                      <div className="mt-0.5 truncate font-mono text-[11px] text-ink-muted">{p.path}</div>
                    </button>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </div>
    </section>
  );
}
