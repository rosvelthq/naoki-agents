import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import type { Chunk, GetProjectPayload, TrackerRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";

function isGetProjectPayload(json: unknown): json is GetProjectPayload {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  return (
    typeof o.id === "string" &&
    typeof o.name === "string" &&
    Array.isArray(o.repositories)
  );
}

function asTrackerChunk(json: unknown): Chunk<TrackerRow> | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) {
    return null;
  }
  const items: TrackerRow[] = [];
  for (const raw of o.items) {
    if (!raw || typeof raw !== "object") {
      continue;
    }
    const t = raw as Record<string, unknown>;
    if (typeof t.id === "string" && typeof t.name === "string") {
      items.push({
        id: t.id,
        name: t.name,
        alias: typeof t.alias === "string" ? t.alias : "",
        integration: typeof t.integration === "string" ? t.integration : "",
      });
    }
  }
  return {
    offset: typeof o.offset === "number" ? o.offset : 0,
    limit: typeof o.limit === "number" ? o.limit : items.length,
    total: typeof o.total === "number" ? o.total : items.length,
    items,
  };
}

export function AppProjectDetailPage() {
  const { projectId = "" } = useParams();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  const [project, setProject] = useState<GetProjectPayload | null>(null);
  const [trackers, setTrackers] = useState<Chunk<TrackerRow> | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      setLoading(true);
      setError(null);
      if (!bearerToken.trim() || !organizationId.trim()) {
        setError("Sign in and set organization id first.");
        setLoading(false);
        return;
      }
      const path = `/v1/projects/${encodeURIComponent(projectId)}`;
      const pRes = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (cancelled) {
        return;
      }
      if (!pRes.ok) {
        setError(apiErrorMessage(pRes));
        setProject(null);
        setTrackers(null);
        setLoading(false);
        return;
      }
      if (!isGetProjectPayload(pRes.json)) {
        setError("Unexpected project response.");
        setLoading(false);
        return;
      }
      setProject(pRes.json);

      const tPath = `/v1/projects/${encodeURIComponent(projectId)}/ticket-trackers?limit=100`;
      const tRes = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: tPath,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (cancelled) {
        return;
      }
      if (!tRes.ok) {
        setTrackers(null);
      } else {
        setTrackers(asTrackerChunk(tRes.json));
      }
      setLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  if (loading) {
    return <p className="text-sm text-ink-secondary">Loading project…</p>;
  }
  if (error) {
    return (
      <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">
        {error}
      </div>
    );
  }
  if (!project) {
    return null;
  }

  return (
    <div className="space-y-8">
      <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-ink-secondary">
        <Link to="/app/projects" className="shrink-0 font-medium text-primary hover:underline">
          Projects
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>
          /
        </span>
        <span
          className="min-w-0 max-w-[min(20rem,55vw)] truncate font-medium text-ink-secondary"
          title={project.name}
          aria-current="page"
        >
          {project.name}
        </span>
      </nav>

      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">{project.name}</h1>
        <p className="mt-1 font-mono text-xs text-ink-muted">{project.id}</p>
      </div>

      <section className="wb-card wb-card-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Repositories</h4>
        {project.repositories.length === 0 ? (
          <p className="mt-2 text-sm text-ink-secondary">None</p>
        ) : (
          <ul className="mt-3 divide-y divide-mint-200">
            {project.repositories.map((r, i) => (
              <li key={r.id || `${r.remote}-${r.localPath}-${i}`} className="py-2 text-sm">
                <span className="font-mono text-ink-secondary">{r.remote || r.localPath}</span>
                <span className="ml-2 text-ink-muted">({r.baseBranch})</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="wb-card wb-card-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Directives</h4>
        {project.directives.length === 0 ? (
          <p className="mt-2 text-sm text-ink-secondary">None</p>
        ) : (
          <ul className="mt-3 divide-y divide-mint-200">
            {project.directives.map((d, i) => (
              <li key={`${d.kind}-${d.name}-${i}`} className="py-2 text-sm">
                <span className="font-medium text-ink-secondary">
                  {d.kind}:{d.name}
                </span>
                <p className="mt-1 text-ink-secondary">{d.content}</p>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="wb-card wb-card-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Ticket trackers</h4>
        {!trackers || trackers.items.length === 0 ? (
          <p className="mt-2 text-sm text-ink-secondary">No trackers loaded.</p>
        ) : (
          <ul className="mt-3 divide-y divide-mint-200">
            {trackers.items.map((t) => (
              <li key={t.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
                <div>
                  <p className="font-medium text-ink">{t.name}</p>
                  <p className="text-xs text-ink-muted">
                    {t.alias} · {t.integration}
                  </p>
                  <p className="font-mono text-xs text-ink-subtle">{t.id}</p>
                </div>
                <Link
                  to={`/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(t.id)}`}
                  className="rounded-md bg-primary px-3 py-1.5 text-sm font-medium text-white hover:bg-primary-hover"
                >
                  Tickets
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
