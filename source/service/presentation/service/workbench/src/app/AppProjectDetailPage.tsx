import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useProjectBroadcastChannel } from "@/lib/useProjectBroadcastChannel";
import type { Chunk, GetProjectPayload, InstallationRow, RepoLinkRow, TemplateRow, TrackerRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";

function isGetProjectPayload(json: unknown): json is GetProjectPayload {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  return (
    typeof o.id === "string" &&
    typeof o.name === "string" &&
    Array.isArray(o.directives)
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

  // Repository creation state.
  const [repoLinks, setRepoLinks] = useState<RepoLinkRow[]>([]);
  const [repoLinksBusy, setRepoLinksBusy] = useState(false);
  const [installations, setInstallations] = useState<InstallationRow[]>([]);
  const [installationsBusy, setInstallationsBusy] = useState(false);
  const [installationsError, setInstallationsError] = useState<string | null>(null);
  const [templates, setTemplates] = useState<TemplateRow[]>([]);
  const [templatesBusy, setTemplatesBusy] = useState(false);
  const [templatesError, setTemplatesError] = useState<string | null>(null);

  // Repo creation form.
  const [createInstallId, setCreateInstallId] = useState("");
  const [createTemplatePkg, setCreateTemplatePkg] = useState("");
  const [createRepoName, setCreateRepoName] = useState("");
  const [createRepoDesc, setCreateRepoDesc] = useState("");
  const [createRepoPrivate, setCreateRepoPrivate] = useState(true);
  const [createBusy, setCreateBusy] = useState(false);
  const [createInfo, setCreateInfo] = useState<string | null>(null);
  const [createJobId, setCreateJobId] = useState<string | null>(null);

  const env = { useProxy, apiBaseUrl, bearerToken, organizationId };

  const loadRepoLinks = useCallback(async (opts?: { quiet?: boolean }) => {
    const quiet = opts?.quiet === true;
    if (!quiet) {
      setRepoLinksBusy(true);
    }
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: `/v1/projects/${encodeURIComponent(projectId)}/repository-links`,
        withOrgHeader: true,
      });
      if (res.ok) {
        const o = res.json as { links?: RepoLinkRow[] } | undefined;
        setRepoLinks(o?.links ?? []);
      }
    } finally {
      if (!quiet) {
        setRepoLinksBusy(false);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useProjectBroadcastChannel({
    projectId,
    accessToken: bearerToken,
    enabled: Boolean(bearerToken.trim() && organizationId.trim() && projectId.trim()),
    onBroadcast: () => {
      void loadRepoLinks({ quiet: true });
    },
  });

  const loadInstallations = useCallback(async () => {
    setInstallationsBusy(true);
    setInstallationsError(null);
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: "/v1/integrations/github/user/installations",
        withOrgHeader: true,
      });
      if (res.ok) {
        const o = res.json as { installations?: InstallationRow[] } | undefined;
        setInstallations(o?.installations ?? []);
      } else {
        setInstallationsError(apiErrorMessage(res));
      }
    } catch (e) {
      setInstallationsError(e instanceof Error ? e.message : String(e));
    } finally {
      setInstallationsBusy(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  const loadTemplates = useCallback(async () => {
    setTemplatesBusy(true);
    setTemplatesError(null);
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: "/v1/templates",
        withOrgHeader: false,
      });
      if (res.ok) {
        const o = res.json as { templates?: TemplateRow[] } | undefined;
        setTemplates(o?.templates ?? []);
      } else {
        setTemplatesError(apiErrorMessage(res));
      }
    } catch (e) {
      setTemplatesError(e instanceof Error ? e.message : String(e));
    } finally {
      setTemplatesBusy(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [useProxy, apiBaseUrl, bearerToken]);

  const handleCreateRepo = useCallback(async () => {
    if (!createTemplatePkg || !createRepoName.trim()) return;
    setCreateBusy(true);
    setCreateInfo(null);
    setCreateJobId(null);
    try {
      const body: Record<string, unknown> = {
        template_id: createTemplatePkg,
        name: createRepoName.trim(),
        description: createRepoDesc.trim(),
        private: createRepoPrivate,
      };
      if (createInstallId) {
        body.installation_id = createInstallId;
      }
      const res = await apiFetch({
        ...env,
        method: "POST",
        path: `/v1/projects/${encodeURIComponent(projectId)}/repositories/initialize`,
        withOrgHeader: true,
        body,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        return;
      }
      const r = res.json as { job_id?: string } | undefined;
      const jobId = r?.job_id ?? "";
      setCreateJobId(jobId);
      setCreateInfo(`Repository initialization enqueued — job ${jobId}`);
      setCreateRepoName("");
      setCreateRepoDesc("");
      void loadRepoLinks();
    } finally {
      setCreateBusy(false);
    }
  }, [createInstallId, createTemplatePkg, createRepoName, createRepoDesc, createRepoPrivate, env, projectId, loadRepoLinks]);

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

      // Load repo links in parallel.
      if (!cancelled) {
        void loadRepoLinks();
        void loadInstallations();
        void loadTemplates();
      }

      setLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId, loadRepoLinks, loadInstallations, loadTemplates]);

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
        <h4 className="text-sm font-semibold text-ink-secondary">Members</h4>
        <Link
          to={`/app/projects/${encodeURIComponent(projectId)}/members`}
          className="mt-2 inline-block text-sm font-medium text-primary hover:underline"
        >
          Manage members →
        </Link>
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

      {/* ── Repository links ──────────────────────────────────────────────── */}
      <section className="wb-card wb-card-pad">
        <div className="flex items-center justify-between">
          <h4 className="text-sm font-semibold text-ink-secondary">Repository links</h4>
          <button type="button" className="wb-button" disabled={repoLinksBusy} onClick={() => void loadRepoLinks()}>
            {repoLinksBusy ? "Loading…" : "Refresh"}
          </button>
        </div>
        {repoLinks.length === 0 ? (
          <p className="mt-2 text-sm text-ink-secondary">None</p>
        ) : (
          <ul className="mt-3 divide-y divide-mint-200 text-sm">
            {repoLinks.map((l) => (
              <li key={l.id} className="flex items-center justify-between py-2">
                <span className="flex items-center gap-2">
                  <span className="font-medium text-ink">{l.repo_full_name}</span>
                  <code className="rounded bg-mint-100 px-1 text-xs">{l.repo_id}</code>
                  <span className="text-xs text-ink-muted">{l.provider}</span>
                </span>
                <span className="text-xs text-ink-muted">{l.created_at}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      {/* ── Create repository ──────────────────────────────────────────────── */}
      <section className="wb-card wb-card-pad space-y-4">
        <h4 className="text-sm font-semibold text-ink-secondary">Create repository from template</h4>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          {/* Installation picker */}
          <label className="space-y-1">
            <span className="text-xs font-medium text-ink-muted">
              Installation {installationsBusy && "(loading…)"}
            </span>
            <div className="flex gap-1">
              <select
                className="wb-input flex-1 text-sm"
                value={createInstallId}
                onChange={(e) => setCreateInstallId(e.target.value)}
              >
                <option value="">— pick —</option>
                {installations.map((i) => (
                  <option key={i.external_id} value={i.external_id}>
                    {i.account_login} ({i.account_type})
                  </option>
                ))}
              </select>
              <button
                type="button"
                className="wb-button text-xs"
                disabled={installationsBusy}
                onClick={loadInstallations}
              >
                ↻
              </button>
            </div>
            {installationsError && (
              <p className="text-xs text-red-700">{installationsError}</p>
            )}
            {!installationsBusy && !installationsError && installations.length === 0 && (
              <p className="text-xs text-ink-muted">No installations. Connect GitHub first.</p>
            )}
          </label>

          {/* Template picker */}
          <label className="space-y-1">
            <span className="text-xs font-medium text-ink-muted">
              Template {templatesBusy && "(loading…)"}
            </span>
            <div className="flex gap-1">
              <select
                className="wb-input flex-1 text-sm"
                value={createTemplatePkg}
                onChange={(e) => setCreateTemplatePkg(e.target.value)}
              >
                <option value="">— pick —</option>
                {templates.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name} (v{t.version})
                  </option>
                ))}
              </select>
              <button
                type="button"
                className="wb-button text-xs"
                disabled={templatesBusy}
                onClick={loadTemplates}
              >
                ↻
              </button>
            </div>
            {templatesError && (
              <p className="text-xs text-red-700">{templatesError}</p>
            )}
          </label>

          {/* Repo name */}
          <label className="space-y-1">
            <span className="text-xs font-medium text-ink-muted">Repository name</span>
            <input
              className="wb-input w-full text-sm font-mono"
              value={createRepoName}
              onChange={(e) => setCreateRepoName(e.target.value)}
              placeholder="my-new-repo"
            />
          </label>

          {/* Description */}
          <label className="space-y-1">
            <span className="text-xs font-medium text-ink-muted">Description</span>
            <input
              className="wb-input w-full text-sm"
              value={createRepoDesc}
              onChange={(e) => setCreateRepoDesc(e.target.value)}
              placeholder="Optional description"
            />
          </label>
        </div>

        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={createRepoPrivate}
            onChange={(e) => setCreateRepoPrivate(e.target.checked)}
          />
          <span className="text-ink-secondary">Private repository</span>
        </label>

        <button
          type="button"
          className="wb-button"
          disabled={
            createBusy ||
            !createTemplatePkg ||
            !createRepoName.trim()
          }
          onClick={handleCreateRepo}
        >
          {createBusy ? "Creating…" : "Create repository"}
        </button>

        {createInfo && (
          <div className="rounded-lg border border-mint-200 bg-mint-50 px-3 py-2 text-sm text-ink">
            {createInfo}
          </div>
        )}

        {createJobId && (
          <div className="rounded-lg bg-mint-50 p-3 text-sm">
            <p className="text-xs text-ink-muted">
              job_id: <code>{createJobId}</code>
            </p>
          </div>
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
