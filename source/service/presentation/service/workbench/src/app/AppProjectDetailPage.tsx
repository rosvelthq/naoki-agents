import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { WbInput, WbSelect } from "@/components/workbench/FormField";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { naokifileStatusLabel, naokifileStatusPending } from "@/lib/naokifileStatus";
import { useProjectBroadcastChannel } from "@/lib/useProjectBroadcastChannel";
import type { Chunk, GetProjectPayload, InstallationRow, ProjectActiveJobRow, RepoLinkRow, TemplateRow, TrackerRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";
import { ProjectVariablesSection } from "@/app/ProjectVariablesSection";

function isGetProjectPayload(json: unknown): json is GetProjectPayload {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  return typeof o.id === "string" && typeof o.name === "string";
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

function naokifileStatusClass(status: string | undefined): string {
  switch ((status ?? "UNCONFIGURED").toUpperCase()) {
    case "RUNNABLE":
      return "bg-mint-200/80 text-mint-900";
    case "EVALUATING":
      return "bg-amber-100 text-amber-900";
    case "FAILED":
      return "bg-red-100 text-red-900";
    case "DISABLED":
      return "bg-zinc-200 text-zinc-700";
    default:
      return "bg-zinc-100 text-zinc-700";
  }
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
  const [activeJobs, setActiveJobs] = useState<ProjectActiveJobRow[]>([]);
  const [branchesByLink, setBranchesByLink] = useState<Record<string, string[]>>({});
  const [branchBusy, setBranchBusy] = useState<string | null>(null);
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

  const loadActiveJobs = useCallback(async () => {
    if (!projectId.trim()) {
      return;
    }
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: `/v1/projects/${encodeURIComponent(projectId)}/jobs/active`,
        withOrgHeader: true,
      });
      if (res.ok) {
        const o = res.json as { jobs?: ProjectActiveJobRow[] } | undefined;
        setActiveJobs(o?.jobs ?? []);
      }
    } catch {
      // Best-effort polling; ignore transient errors.
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const needsNaokifilePoll =
    repoLinks.some((link) => naokifileStatusPending(link.naokifile_status)) ||
    activeJobs.some(
      (job) =>
        job.kind === "NAOKIFILE_EVALUATION" || job.kind === "REPOSITORY_INITIALIZATION",
    );

  const hasActiveNaokifileEval = activeJobs.some(
    (j) =>
      j.kind === "NAOKIFILE_EVALUATION" &&
      (j.status === "RUNNING" || j.status === "QUEUED"),
  );

  useEffect(() => {
    if (!needsNaokifilePoll) {
      return;
    }
    void loadActiveJobs();
    const id = window.setInterval(() => {
      void loadRepoLinks({ quiet: true });
      void loadActiveJobs();
    }, 4000);
    return () => window.clearInterval(id);
  }, [needsNaokifilePoll, loadRepoLinks, loadActiveJobs]);

  useProjectBroadcastChannel({
    projectId,
    accessToken: bearerToken,
    enabled: Boolean(bearerToken.trim() && organizationId.trim() && projectId.trim()),
    onBroadcast: () => {
      void loadRepoLinks({ quiet: true });
      void loadActiveJobs();
    },
  });

  const loadBranches = useCallback(async (link: RepoLinkRow) => {
    setBranchBusy(`load:${link.id}`);
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: `/v1/projects/${encodeURIComponent(projectId)}/repository-links/${encodeURIComponent(link.id)}/branches`,
        withOrgHeader: true,
      });
      if (res.ok) {
        const o = res.json as { branches?: string[] } | undefined;
        setBranchesByLink((prev) => ({ ...prev, [link.id]: o?.branches ?? [] }));
      }
    } finally {
      setBranchBusy(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const updateBranch = useCallback(async (link: RepoLinkRow, branch: string) => {
    setBranchBusy(`set:${link.id}`);
    try {
      const res = await apiFetch({
        ...env,
        method: "PATCH",
        path: `/v1/projects/${encodeURIComponent(projectId)}/repository-links/${encodeURIComponent(link.id)}/default-branch`,
        withOrgHeader: true,
        body: { branch },
      });
      if (res.ok) {
        setRepoLinks((prev) =>
          prev.map((l) => (l.id === link.id ? { ...l, default_branch: branch } : l)),
        );
      }
    } finally {
      setBranchBusy(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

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
        void loadActiveJobs();
        void loadInstallations();
        void loadTemplates();
      }

      setLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId, loadRepoLinks, loadActiveJobs, loadInstallations, loadTemplates]);

  if (loading) {
    return <p className="text-sm text-ink-secondary">Loading project…</p>;
  }
  if (error) {
    return <p className="text-sm text-red-800">{error}</p>;
  }
  if (!project) {
    return null;
  }

  const membersPath = `/app/projects/${encodeURIComponent(projectId)}/members`;
  const mcpServersPath = `/app/mcp-servers`;

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Projects", to: "/app/projects" },
          { label: project.name, current: true, title: project.name },
        ]}
      />

      <GuidedPageIntro
        title={project.name}
        description={<code className="text-xs">{project.id}</code>}
        actions={
          <div className="flex items-center gap-4">
            <Link to={mcpServersPath} className="text-sm font-medium text-primary hover:underline">
              MCP servers →
            </Link>
            <Link to={membersPath} className="text-sm font-medium text-primary hover:underline">
              Members →
            </Link>
          </div>
        }
      />

      <GuidedSection title="Ticket trackers" divided>
        {!trackers || trackers.items.length === 0 ? (
          <p className="text-sm text-ink-secondary">No trackers loaded.</p>
        ) : (
          <ul className="wb-list">
            {trackers.items.map((tracker) => (
              <li key={tracker.id} className="wb-list-row">
                <div className="min-w-0">
                  <p className="font-medium text-ink">{tracker.name}</p>
                  <p className="text-xs text-ink-muted">
                    {tracker.alias} · {tracker.integration}
                  </p>
                  <p className="font-mono text-[11px] text-ink-subtle">{tracker.id}</p>
                </div>
                <Link
                  to={`/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(tracker.id)}`}
                  className="shrink-0 text-sm font-medium text-primary hover:underline"
                >
                  Tickets →
                </Link>
              </li>
            ))}
          </ul>
        )}
      </GuidedSection>

      <GuidedSection
        title="Repository links"
        divided
        actions={
          <RefreshButton loading={repoLinksBusy} onClick={() => void loadRepoLinks()} />
        }
      >
        {repoLinks.length === 0 ? (
          <p className="text-sm text-ink-secondary">None linked yet.</p>
        ) : (
          <ul className="wb-list text-sm">
            {repoLinks.map((link) => {
              const branches = branchesByLink[link.id];
              const loadingBranches = branchBusy === `load:${link.id}`;
              const savingBranch = branchBusy === `set:${link.id}`;
              const nfStatusRaw = link.naokifile_status ?? "UNCONFIGURED";
              const displayNaokifileStatus =
                naokifileStatusPending(nfStatusRaw) && hasActiveNaokifileEval
                  ? "EVALUATING"
                  : nfStatusRaw;
              const nfStatus = displayNaokifileStatus.toUpperCase();
              const nfPending = naokifileStatusPending(displayNaokifileStatus);
              return (
                <li key={link.id} className="wb-list-row flex-wrap gap-y-2">
                  <span className="flex min-w-0 flex-wrap items-center gap-2">
                    <span className="font-medium text-ink">{link.repo_full_name}</span>
                    <code className="text-xs text-ink-muted">{link.repo_id}</code>
                    <span className="rounded bg-mint-200/80 px-1.5 py-0.5 text-[10px] font-medium uppercase text-mint-900">
                      {link.provider}
                    </span>
                    <span
                      className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium ${naokifileStatusClass(displayNaokifileStatus)}`}
                      title={link.naokifile_error ?? undefined}
                    >
                      {nfPending ? (
                        <span className="inline-block h-2 w-2 animate-pulse rounded-full bg-current opacity-70" />
                      ) : null}
                      {naokifileStatusLabel(displayNaokifileStatus)}
                    </span>
                    {nfStatus === "FAILED" && link.naokifile_error ? (
                      <span className="max-w-xs truncate text-xs text-red-700" title={link.naokifile_error}>
                        {link.naokifile_error}
                      </span>
                    ) : null}
                  </span>
                  <span className="flex shrink-0 items-center gap-2">
                    {branches ? (
                      <label className="flex items-center gap-1">
                        <span className="text-xs text-ink-muted">Branch:</span>
                        <WbSelect
                          className="text-xs"
                          value={link.default_branch}
                          disabled={savingBranch}
                          onChange={(e) => void updateBranch(link, e.target.value)}
                        >
                          {branches.map((b) => (
                            <option key={b} value={b}>{b}</option>
                          ))}
                        </WbSelect>
                        {savingBranch ? <span className="text-xs text-ink-muted">Saving…</span> : null}
                      </label>
                    ) : (
                      <span className="flex items-center gap-1">
                        <code className="text-xs text-ink-muted">{link.default_branch || "main"}</code>
                        <WbButton
                          type="button"
                          size="sm"
                          disabled={loadingBranches}
                          onClick={() => void loadBranches(link)}
                        >
                          {loadingBranches ? "…" : "Change branch"}
                        </WbButton>
                      </span>
                    )}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </GuidedSection>

      <ProjectVariablesSection
        projectId={projectId}
        repoLinks={repoLinks}
        useProxy={useProxy}
        apiBaseUrl={apiBaseUrl}
        bearerToken={bearerToken}
        organizationId={organizationId}
      />

      <GuidedSection title="Automations" divided>
        <Link
          to={`/app/projects/${encodeURIComponent(project.id)}/automations`}
          className="text-sm font-medium text-primary hover:underline"
        >
          Manage Actions for this project →
        </Link>
      </GuidedSection>

      <GuidedSection title="Directives" divided>
        <Link
          to={`/app/directives?projectId=${encodeURIComponent(project.id)}`}
          className="text-sm font-medium text-primary hover:underline"
        >
          Directives for this project →
        </Link>
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>Create repository from template</summary>
        <div className="mt-4 max-w-2xl space-y-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="space-y-1">
              <span className="text-xs font-medium text-ink-muted">
                Installation {installationsBusy ? "(loading…)" : ""}
              </span>
              <div className="flex gap-1">
                <WbSelect
                  className="flex-1 text-sm"
                  value={createInstallId}
                  onChange={(e) => setCreateInstallId(e.target.value)}
                >
                  <option value="">— pick —</option>
                  {installations.map((installation) => (
                    <option key={installation.external_id} value={installation.external_id}>
                      {installation.account_login} ({installation.account_type})
                    </option>
                  ))}
                </WbSelect>
                <WbButton
                  type="button"
                  size="sm"
                  disabled={installationsBusy}
                  onClick={() => void loadInstallations()}
                >
                  ↻
                </WbButton>
              </div>
              {installationsError ? (
                <p className="text-xs text-red-700">{installationsError}</p>
              ) : null}
              {!installationsBusy && !installationsError && installations.length === 0 ? (
                <p className="text-xs text-ink-muted">No installations. Connect GitHub first.</p>
              ) : null}
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-ink-muted">
                Template {templatesBusy ? "(loading…)" : ""}
              </span>
              <div className="flex gap-1">
                <WbSelect
                  className="flex-1 text-sm"
                  value={createTemplatePkg}
                  onChange={(e) => setCreateTemplatePkg(e.target.value)}
                >
                  <option value="">— pick —</option>
                  {templates.map((template) => (
                    <option key={template.id} value={template.id}>
                      {template.name} (v{template.version})
                    </option>
                  ))}
                </WbSelect>
                <WbButton
                  type="button"
                  size="sm"
                  disabled={templatesBusy}
                  onClick={() => void loadTemplates()}
                >
                  ↻
                </WbButton>
              </div>
              {templatesError ? <p className="text-xs text-red-700">{templatesError}</p> : null}
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-ink-muted">Repository name</span>
              <WbInput
                className="font-mono text-sm"
                value={createRepoName}
                onChange={(e) => setCreateRepoName(e.target.value)}
                placeholder="my-new-repo"
              />
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-ink-muted">Description</span>
              <WbInput
                className="text-sm"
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

          <WbButton
            type="button"
            variant="primary"
            disabled={createBusy || !createTemplatePkg || !createRepoName.trim()}
            onClick={() => void handleCreateRepo()}
          >
            {createBusy ? "Creating…" : "Create repository"}
          </WbButton>

          {createInfo ? <p className="text-sm text-ink-secondary">{createInfo}</p> : null}
          {createJobId ? (
            <p className="text-xs text-ink-muted">
              job_id: <code>{createJobId}</code>
            </p>
          ) : null}
        </div>
      </details>
    </div>
  );
}
