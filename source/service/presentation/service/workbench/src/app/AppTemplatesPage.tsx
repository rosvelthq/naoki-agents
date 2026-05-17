import { useCallback, useEffect, useState } from "react";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import type { TemplateRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";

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
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);

  const [templates, setTemplates] = useState<TemplateRow[]>([]);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [selectedPkg, setSelectedPkg] = useState<string | null>(null);
  const [detail, setDetail] = useState<TemplateRow | null>(null);
  const [detailBusy, setDetailBusy] = useState(false);

  const [versions, setVersions] = useState<TemplateRow[]>([]);
  const [versionsBusy, setVersionsBusy] = useState(false);

  const env = { useProxy, apiBaseUrl, bearerToken };

  const loadList = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: "/v1/templates",
        withOrgHeader: false,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setTemplates([]);
        setTotal(0);
        return;
      }
      const parsed = isTemplateList(res.json);
      if (parsed) {
        setTemplates(parsed.templates);
        setTotal(parsed.total);
      } else {
        setError("Unexpected response");
      }
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [useProxy, apiBaseUrl, bearerToken]);

  useEffect(() => {
    if (bearerToken.trim()) {
      void loadList();
    } else {
      setError("Sign in first.");
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bearerToken]);

  const loadDetail = useCallback(
    async (packageId: string) => {
      setSelectedPkg(packageId);
      setDetail(null);
      setVersions([]);
      setDetailBusy(true);
      try {
        const res = await apiFetch({
          ...env,
          method: "GET",
          path: `/v1/templates/${encodeURIComponent(packageId)}`,
          withOrgHeader: false,
        });
        if (!res.ok) {
          setError(apiErrorMessage(res));
          return;
        }
        const parsed = isTemplate(res.json);
        if (parsed) setDetail(parsed);
        else setError("Unexpected template response");
      } finally {
        setDetailBusy(false);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [useProxy, apiBaseUrl, bearerToken],
  );

  const loadVersions = useCallback(
    async (packageId: string) => {
      setVersionsBusy(true);
      try {
        const res = await apiFetch({
          ...env,
          method: "GET",
          path: `/v1/templates/${encodeURIComponent(packageId)}/versions`,
          withOrgHeader: false,
        });
        if (!res.ok) {
          setError(apiErrorMessage(res));
          return;
        }
        const parsed = isVersionList(res.json);
        if (parsed) setVersions(parsed);
      } finally {
        setVersionsBusy(false);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [useProxy, apiBaseUrl, bearerToken],
  );

  function selectTemplate(packageId: string) {
    void loadDetail(packageId);
    void loadVersions(packageId);
  }

  return (
    <div className="space-y-8">
      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">Template marketplace</h1>
        <p className="mt-1 text-sm text-ink-muted">
          Browse project scaffolds available for repository creation.
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">{error}</div>
      )}

      {!bearerToken.trim() && (
        <div className="rounded-xl border border-amber-200/80 bg-amber-50/90 px-4 py-3 text-sm text-amber-950 shadow-sm">
          Sign in first.
        </div>
      )}

      {/* ── Template list ──────────────────────────────────────────────────── */}
      <section className="wb-card wb-card-pad">
        <div className="flex items-center justify-between">
          <h4 className="text-sm font-semibold text-ink-secondary">
            Templates {total > 0 && <span className="font-normal text-ink-muted">({total})</span>}
          </h4>
          <button type="button" className="wb-button" disabled={loading} onClick={loadList}>
            {loading ? "Loading…" : "Refresh"}
          </button>
        </div>

        {templates.length === 0 && !loading && (
          <p className="mt-3 text-sm text-ink-secondary">No templates available.</p>
        )}

        {templates.length > 0 && (
          <ul className="mt-3 divide-y divide-border/50">
            {templates.map((t) => (
              <li
                key={t.id}
                className={`cursor-pointer py-3 transition-colors hover:bg-mint-50/50 ${
                  selectedPkg === t.package_id ? "bg-mint-50" : ""
                }`}
                onClick={() => selectTemplate(t.package_id)}
              >
                <div className="flex items-center gap-2">
                  <span className="font-medium text-ink">{t.name}</span>
                  <code className="rounded bg-mint-100 px-1.5 py-0.5 text-xs">{t.package_id}</code>
                  <span className="text-xs text-ink-muted">v{t.version}</span>
                  {t.deprecated_at && (
                    <span className="rounded bg-amber-100 px-1.5 py-0.5 text-xs text-amber-800">deprecated</span>
                  )}
                </div>
                {t.description && (
                  <p className="mt-1 text-sm text-ink-secondary line-clamp-1">{t.description}</p>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      {/* ── Template detail ────────────────────────────────────────────────── */}
      {selectedPkg && (
        <section className="wb-card wb-card-pad space-y-4">
          <h4 className="text-sm font-semibold text-ink-secondary">
            Detail: <code className="rounded bg-mint-100 px-1.5 py-0.5 text-xs">{selectedPkg}</code>
          </h4>

          {detailBusy && <p className="text-sm text-ink-muted">Loading…</p>}

          {detail && (
            <div className="space-y-3 text-sm">
              <div className="grid grid-cols-[120px_1fr] gap-x-4 gap-y-1">
                <span className="text-ink-muted">Name</span>
                <span className="font-medium text-ink">{detail.name}</span>

                <span className="text-ink-muted">Version</span>
                <span className="text-ink">{detail.version}</span>

                <span className="text-ink-muted">Package ID</span>
                <code className="text-xs">{detail.package_id}</code>

                {detail.published_at && (
                  <>
                    <span className="text-ink-muted">Published</span>
                    <span className="text-ink">{detail.published_at}</span>
                  </>
                )}

                {detail.deprecated_at && (
                  <>
                    <span className="text-ink-muted">Deprecated</span>
                    <span className="text-amber-700">{detail.deprecated_at}</span>
                  </>
                )}
              </div>

              {detail.description && (
                <div>
                  <p className="text-xs font-medium text-ink-muted mb-1">Description</p>
                  <p className="text-ink-secondary">{detail.description}</p>
                </div>
              )}

              {detail.naokifile && (
                <div>
                  <p className="text-xs font-medium text-ink-muted mb-1">NAOKIFILE</p>
                  <pre className="rounded-lg bg-mint-50 p-3 text-xs overflow-x-auto max-h-64">
                    {detail.naokifile}
                  </pre>
                </div>
              )}
            </div>
          )}

          {/* Versions */}
          <div>
            <div className="flex items-center gap-2">
              <h5 className="text-xs font-semibold text-ink-muted uppercase tracking-wider">Versions</h5>
              <button
                type="button"
                className="text-xs text-primary hover:underline"
                disabled={versionsBusy}
                onClick={() => loadVersions(selectedPkg)}
              >
                {versionsBusy ? "Loading…" : "Refresh"}
              </button>
            </div>
            {versions.length > 0 && (
              <ul className="mt-2 divide-y divide-border/50 text-sm">
                {versions.map((v) => (
                  <li key={v.id} className="flex items-center gap-3 py-1.5">
                    <span className="font-medium">v{v.version}</span>
                    <code className="rounded bg-mint-100 px-1 text-xs">{v.id}</code>
                    {v.published_at && <span className="text-xs text-ink-muted">{v.published_at}</span>}
                    {v.deprecated_at && (
                      <span className="rounded bg-amber-100 px-1 py-0.5 text-xs text-amber-800">deprecated</span>
                    )}
                  </li>
                ))}
              </ul>
            )}
            {versions.length === 0 && !versionsBusy && (
              <p className="mt-1 text-xs text-ink-muted">No versions loaded.</p>
            )}
          </div>
        </section>
      )}
    </div>
  );
}
