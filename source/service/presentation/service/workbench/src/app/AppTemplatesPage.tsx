import { useCallback, useState } from "react";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { Callout } from "@/components/workbench/Callout";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { KeyValueGrid } from "@/components/workbench/KeyValueGrid";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import type { TemplateRow } from "@/app/types";

function isTemplateList(
  json: unknown,
): { templates: TemplateRow[]; total: number } | null {
  if (!json || typeof json !== "object") return null;
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.templates)) return null;
  const templates: TemplateRow[] = [];
  for (const t of o.templates) {
    if (!t || typeof t !== "object") continue;
    const r = t as Record<string, unknown>;
    if (typeof r.package_id !== "string") continue;
    templates.push({
      id: typeof r.id === "string" ? r.id : "",
      package_id: r.package_id,
      version: typeof r.version === "number" ? r.version : 0,
      name: typeof r.name === "string" ? r.name : "",
      description: typeof r.description === "string" ? r.description : "",
      naokifile: typeof r.naokifile === "string" ? r.naokifile : "",
      published_at: typeof r.published_at === "string" ? r.published_at : undefined,
      deprecated_at: typeof r.deprecated_at === "string" ? r.deprecated_at : undefined,
    });
  }
  return { templates, total: typeof o.total === "number" ? o.total : templates.length };
}

function isTemplate(json: unknown): TemplateRow | null {
  if (!json || typeof json !== "object") return null;
  const r = json as Record<string, unknown>;
  if (typeof r.package_id !== "string") return null;
  return {
    id: typeof r.id === "string" ? r.id : "",
    package_id: r.package_id,
    version: typeof r.version === "number" ? r.version : 0,
    name: typeof r.name === "string" ? r.name : "",
    description: typeof r.description === "string" ? r.description : "",
    naokifile: typeof r.naokifile === "string" ? r.naokifile : "",
    published_at: typeof r.published_at === "string" ? r.published_at : undefined,
    deprecated_at: typeof r.deprecated_at === "string" ? r.deprecated_at : undefined,
  };
}

function isVersionList(json: unknown): TemplateRow[] | null {
  if (!json || typeof json !== "object") return null;
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.versions)) return null;
  const versions: TemplateRow[] = [];
  for (const t of o.versions) {
    const parsed = isTemplate(t);
    if (parsed) versions.push(parsed);
  }
  return versions;
}

export function AppTemplatesPage() {
  const { useProxy, apiBaseUrl, bearerToken, signedIn } = useWorkbenchSession();
  const [total, setTotal] = useState(0);

  const [selectedPkg, setSelectedPkg] = useState<string | null>(null);
  const [detail, setDetail] = useState<TemplateRow | null>(null);
  const [detailBusy, setDetailBusy] = useState(false);
  const [detailError, setDetailError] = useState<string | null>(null);

  const [versions, setVersions] = useState<TemplateRow[]>([]);
  const [versionsBusy, setVersionsBusy] = useState(false);

  const loadTemplates = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/templates",
      bearerToken,
      withOrgHeader: false,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    const parsed = isTemplateList(res.json);
    if (!parsed) {
      throw new Error("Unexpected response");
    }
    setTotal(parsed.total);
    return parsed.templates;
  }, [useProxy, apiBaseUrl, bearerToken]);

  const { items: templates, status, error, refresh, loading } = useAsyncList({
    enabled: signedIn,
    load: loadTemplates,
  });

  const loadDetail = useCallback(
    async (packageId: string) => {
      setSelectedPkg(packageId);
      setDetail(null);
      setVersions([]);
      setDetailError(null);
      setDetailBusy(true);
      try {
        const res = await apiFetch({
          useProxy,
          apiBaseUrl,
          method: "GET",
          path: `/v1/templates/${encodeURIComponent(packageId)}`,
          bearerToken,
          withOrgHeader: false,
        });
        if (!res.ok) {
          setDetailError(apiErrorMessage(res));
          return;
        }
        const parsed = isTemplate(res.json);
        if (parsed) {
          setDetail(parsed);
        } else {
          setDetailError("Unexpected template response");
        }
      } finally {
        setDetailBusy(false);
      }
    },
    [useProxy, apiBaseUrl, bearerToken],
  );

  const loadVersions = useCallback(
    async (packageId: string) => {
      setVersionsBusy(true);
      try {
        const res = await apiFetch({
          useProxy,
          apiBaseUrl,
          method: "GET",
          path: `/v1/templates/${encodeURIComponent(packageId)}/versions`,
          bearerToken,
          withOrgHeader: false,
        });
        if (!res.ok) {
          setDetailError(apiErrorMessage(res));
          return;
        }
        const parsed = isVersionList(res.json);
        if (parsed) {
          setVersions(parsed);
        }
      } finally {
        setVersionsBusy(false);
      }
    },
    [useProxy, apiBaseUrl, bearerToken],
  );

  function selectTemplate(packageId: string) {
    void loadDetail(packageId);
    void loadVersions(packageId);
  }

  const listTitle =
    total > 0 ? (
      <>
        Catalog <span className="font-normal text-ink-muted">({total})</span>
      </>
    ) : (
      "Catalog"
    );

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Templates"
        description="Project scaffolds for repository initialization. Bearer only — no org header."
      />

      <GuidedSection
        title={listTitle}
        actions={
          <RefreshButton loading={loading} disabled={!signedIn} onClick={() => void refresh()} />
        }
        divided={Boolean(selectedPkg)}
      >
        <AsyncFeedback
          canLoad={signedIn}
          gate={<SessionGate requirement="bearer" />}
          status={status}
          error={error}
          empty={
            templates.length === 0 ? (
              <p className="text-sm text-ink-secondary">No templates available.</p>
            ) : undefined
          }
        />

        {templates.length > 0 ? (
          <ul className="space-y-1">
            {templates.map((t) => (
              <li key={t.id}>
                <button
                  type="button"
                  className={`-mx-2 w-[calc(100%+1rem)] rounded-lg px-2 py-3 text-left transition-colors hover:bg-mint-50/60 ${
                    selectedPkg === t.package_id ? "bg-mint-50/80" : ""
                  }`}
                  onClick={() => selectTemplate(t.package_id)}
                >
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <span className="font-medium text-ink">{t.name}</span>
                    <code className="text-xs text-ink-muted">{t.package_id}</code>
                    <span className="text-xs text-ink-subtle">v{t.version}</span>
                    {t.deprecated_at ? (
                      <span className="text-xs text-amber-800">deprecated</span>
                    ) : null}
                  </div>
                  {t.description ? (
                    <p className="mt-1 line-clamp-2 text-sm leading-relaxed text-ink-secondary">
                      {t.description}
                    </p>
                  ) : null}
                </button>
              </li>
            ))}
          </ul>
        ) : null}
      </GuidedSection>

      {selectedPkg ? (
        <GuidedSection
          title={
            <>
              <code className="text-sm font-normal text-ink-secondary">{selectedPkg}</code>
            </>
          }
        >
          {detailError ? (
            <Callout tone="warning" title="Could not load template">
              {detailError}
            </Callout>
          ) : null}

          {detailBusy ? <p className="text-sm text-ink-muted">Loading…</p> : null}

          {detail ? (
            <div className="space-y-6">
              <KeyValueGrid
                rows={[
                  { label: "Name", value: <span className="font-medium">{detail.name}</span> },
                  { label: "Version", value: detail.version },
                  { label: "Package ID", value: <code className="text-xs">{detail.package_id}</code> },
                  ...(detail.published_at ? [{ label: "Published", value: detail.published_at }] : []),
                  ...(detail.deprecated_at
                    ? [
                        {
                          label: "Deprecated",
                          value: <span className="text-amber-700">{detail.deprecated_at}</span>,
                        },
                      ]
                    : []),
                ]}
              />

              {detail.description ? (
                <p className="text-sm leading-relaxed text-ink-secondary">{detail.description}</p>
              ) : null}

              {detail.naokifile ? (
                <pre className="max-h-64 overflow-x-auto rounded-lg bg-mint-50/80 p-4 text-xs leading-relaxed">
                  {detail.naokifile}
                </pre>
              ) : null}
            </div>
          ) : null}

          <div className="space-y-3 pt-2">
            <div className="flex flex-wrap items-center gap-3">
              <span className="text-xs font-medium uppercase tracking-wide text-ink-muted">Versions</span>
              <RefreshButton
                label="Refresh"
                loading={versionsBusy}
                disabled={!selectedPkg}
                onClick={() => selectedPkg && void loadVersions(selectedPkg)}
              />
            </div>
            {versions.length > 0 ? (
              <ul className="space-y-2 text-sm text-ink-secondary">
                {versions.map((v) => (
                  <li key={v.id} className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <span className="font-medium text-ink">v{v.version}</span>
                    <code className="text-xs text-ink-muted">{v.id}</code>
                    {v.published_at ? <span className="text-xs">{v.published_at}</span> : null}
                    {v.deprecated_at ? <span className="text-xs text-amber-800">deprecated</span> : null}
                  </li>
                ))}
              </ul>
            ) : (
              !versionsBusy && <p className="text-xs text-ink-muted">No versions loaded yet.</p>
            )}
          </div>
        </GuidedSection>
      ) : null}
    </div>
  );
}
