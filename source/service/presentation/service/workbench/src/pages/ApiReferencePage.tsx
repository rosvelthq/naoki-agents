import { useMemo, useState } from "react";

import { Callout } from "@/components/workbench/Callout";
import { CodePath } from "@/components/workbench/CodePath";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { PageHeader } from "@/components/workbench/PageHeader";
import { RoutePresetRow } from "@/components/workbench/RoutePresetRow";
import { ScopeFilterBar } from "@/components/workbench/ScopeFilterBar";
import { WbInput } from "@/components/workbench/FormField";
import { ROUTE_PRESETS } from "@/data/routePresets";
import {
  countPresetsByScope,
  filterPresets,
  presetCoverageHint,
  type ScopeFilter,
} from "@/lib/routePresetCatalog";
import { presetGroupLabel } from "@/lib/routeScope";

export function ApiReferencePage() {
  const [filter, setFilter] = useState("");
  const [scopeFilter, setScopeFilter] = useState<ScopeFilter>("all");

  const scopeCounts = useMemo(() => {
    const byScope = countPresetsByScope();
    return { ...byScope, all: ROUTE_PRESETS.length };
  }, []);

  const filtered = useMemo(
    () => filterPresets(ROUTE_PRESETS, { query: filter, scope: scopeFilter }),
    [filter, scopeFilter],
  );

  const coverageHint = presetCoverageHint(ROUTE_PRESETS.length);

  const grouped = useMemo(() => {
    const m = new Map<string, typeof ROUTE_PRESETS>();
    for (const p of filtered) {
      const g = presetGroupLabel(p.label);
      const list = m.get(g) ?? [];
      list.push(p);
      m.set(g, list);
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [filtered]);

  return (
    <div className="wb-stack">
      <PageHeader
        title="API reference"
        description={
          <>
            Presets mirror <CodePath path="source/service/adapters/httpapi/platform/routes.go" /> — schemas in{" "}
            <CodePath path="source/service/adapters/httpapi/platform/docs/openapi.yaml" />.
          </>
        }
      />

      {coverageHint ? (
        <Callout tone="warning" title="Preset coverage">
          {coverageHint}
        </Callout>
      ) : (
        <p className="text-sm text-ink-muted">
          {ROUTE_PRESETS.length} routes — select a row to open prefilled in the playground.
        </p>
      )}

      <GuidedSection>
        <ScopeFilterBar value={scopeFilter} onChange={setScopeFilter} counts={scopeCounts} />

        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <WbInput
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Search routes…"
            className="sm:max-w-md"
            aria-label="Search API routes"
          />
          <span className="text-sm text-ink-muted">
            {filtered.length} of {ROUTE_PRESETS.length}
          </span>
        </div>
      </GuidedSection>

      {grouped.length === 0 ? (
        <p className="text-sm text-ink-secondary">No routes match this filter.</p>
      ) : (
        grouped.map(([group, presets], index) => (
          <GuidedSection key={group} title={group} divided={index < grouped.length - 1}>
            <ul className="divide-y divide-border/40">
              {presets.map((preset) => (
                <RoutePresetRow key={preset.id} preset={preset} />
              ))}
            </ul>
          </GuidedSection>
        ))
      )}
    </div>
  );
}
