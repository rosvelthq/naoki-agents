import { useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";

import { apiErrorMessage, apiFetch } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

type InstallationDTO = {
  external_id: string;
  account_id: number;
  account_login: string;
  account_type: string;
  status: string;
};

type RepoDTO = {
  repo_id: number;
  full_name: string;
  private: boolean;
  admin: boolean;
};

type RepoLinkDTO = {
  id: string;
  project_id: string;
  installation_id: string;
  provider: string;
  repo_id: number;
  repo_full_name: string;
  created_by_user_id: string;
  created_at: string;
};

type ProjectRow = {
  id: string;
  name: string;
};

type ApiEnv = {
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

export function GitHubOAuthPage() {
  const [params] = useSearchParams();
  const callbackStatus = params.get("status");
  const callbackLogin = params.get("login") ?? "";

  // Zustand v5 compares selector results by reference, so returning a fresh
  // object each render would loop. Select primitives individually and memo
  // the composite for downstream callbacks.
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const env: ApiEnv = useMemo(
    () => ({ useProxy, apiBaseUrl, bearerToken, organizationId }),
    [useProxy, apiBaseUrl, bearerToken, organizationId],
  );

  const [installations, setInstallations] = useState<InstallationDTO[]>([]);
  const [selectedInstallation, setSelectedInstallation] = useState<string | null>(null);
  const [repos, setRepos] = useState<RepoDTO[]>([]);
  const [projects, setProjects] = useState<ProjectRow[]>([]);
  const [projectId, setProjectId] = useState<string>("");
  const [links, setLinks] = useState<RepoLinkDTO[]>([]);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  const envReady = !!env.bearerToken && !!env.organizationId;

  const selectedInstallationLogin = useMemo(
    () => installations.find((i) => i.external_id === selectedInstallation)?.account_login ?? selectedInstallation,
    [installations, selectedInstallation],
  );

  const connect = useCallback(async () => {
    setError(null);
    setInfo(null);
    setBusy("connect");
    try {
      const res = await apiFetch({
        ...env,
        method: "POST",
        path: "/v1/integrations/github/oauth/start",
        withOrgHeader: true,
        body: { organization_id: env.organizationId },
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        return;
      }
      const r = res.json as { redirect_url?: string } | undefined;
      if (!r?.redirect_url) {
        setError("start response missing redirect_url");
        return;
      }
      window.location.href = r.redirect_url;
    } finally {
      setBusy(null);
    }
  }, [env]);

  const loadInstallations = useCallback(async () => {
    setError(null);
    setBusy("installations");
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: "/v1/integrations/github/user/installations",
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setInstallations([]);
        return;
      }
      const r = res.json as { installations?: InstallationDTO[] } | undefined;
      setInstallations(r?.installations ?? []);
    } finally {
      setBusy(null);
    }
  }, [env]);

  const loadRepos = useCallback(
    async (externalId: string) => {
      setError(null);
      setBusy("repos");
      setSelectedInstallation(externalId);
      try {
        const res = await apiFetch({
          ...env,
          method: "GET",
          path: `/v1/integrations/github/user/installations/${encodeURIComponent(externalId)}/repositories`,
          withOrgHeader: true,
        });
        if (!res.ok) {
          setError(apiErrorMessage(res));
          setRepos([]);
          return;
        }
        const r = res.json as { repositories?: RepoDTO[] } | undefined;
        setRepos(r?.repositories ?? []);
      } finally {
        setBusy(null);
      }
    },
    [env],
  );

  const loadProjects = useCallback(async () => {
    setError(null);
    setBusy("projects");
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: "/v1/projects?limit=100",
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setProjects([]);
        return;
      }
      const r = res.json as { items?: { id?: string; name?: string }[] } | undefined;
      setProjects(
        (r?.items ?? [])
          .filter((p) => typeof p.id === "string" && typeof p.name === "string")
          .map((p) => ({ id: p.id as string, name: p.name as string })),
      );
    } finally {
      setBusy(null);
    }
  }, [env]);

  const loadLinks = useCallback(
    async (pid?: string) => {
      const target = pid ?? projectId;
      if (!target) {
        setLinks([]);
        return;
      }
      setError(null);
      setBusy("links");
      try {
        const res = await apiFetch({
          ...env,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(target)}/repository-links`,
          withOrgHeader: true,
        });
        if (!res.ok) {
          setError(apiErrorMessage(res));
          setLinks([]);
          return;
        }
        const r = res.json as { links?: RepoLinkDTO[] } | undefined;
        setLinks(r?.links ?? []);
      } finally {
        setBusy(null);
      }
    },
    [env, projectId],
  );

  const linkRepo = useCallback(
    async (repo: RepoDTO) => {
      if (!projectId || !selectedInstallation) {
        setError("Enter a project id and pick an installation first.");
        return;
      }
      setError(null);
      setInfo(null);
      setBusy(`link:${repo.repo_id}`);
      try {
        const res = await apiFetch({
          ...env,
          method: "POST",
          path: `/v1/projects/${encodeURIComponent(projectId)}/repository-links`,
          withOrgHeader: true,
          body: {
            external_installation_id: selectedInstallation,
            repo_id: repo.repo_id,
          },
        });
        if (!res.ok) {
          setError(apiErrorMessage(res));
          return;
        }
        setInfo(`Linked ${repo.full_name}`);
        await loadLinks();
      } finally {
        setBusy(null);
      }
    },
    [env, projectId, selectedInstallation, loadLinks],
  );

  // When arriving back from OAuth success, load installations immediately —
  // the user just authorized GitHub so this is the expected next step.
  useEffect(() => {
    if (callbackStatus === "ok") {
      setInfo(`GitHub connected as ${callbackLogin}`);
      if (envReady) {
        void loadInstallations();
      }
    } else if (callbackStatus === "error") {
      setError("OAuth callback failed. Try again or check service logs.");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [callbackStatus, callbackLogin]);

  // Load projects as soon as credentials are available so the selector is ready.
  useEffect(() => {
    if (envReady) {
      void loadProjects();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [envReady]);

  function handleProjectChange(id: string) {
    setProjectId(id);
    setLinks([]);
    if (id) {
      void loadLinks(id);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-ink">GitHub OAuth (user)</h2>
        <p className="mt-1 max-w-2xl text-sm text-ink-muted">
          Plan-07 flow: connect your GitHub identity, list the installations GitHub itself says you can see,
          pick repositories under one of them, and link them to a Naoki project in the current tenant.
        </p>
      </div>

      {!envReady && (
        <div className="rounded-xl border border-amber-200/80 bg-amber-50/90 px-4 py-3 text-sm text-amber-950 shadow-sm">
          Set bearer token + X-Organization-Id in <span className="font-medium">Settings</span> first.
        </div>
      )}

      {error && (
        <div className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">{error}</div>
      )}
      {info && (
        <div className="rounded-xl border border-mint-200 bg-mint-50 px-4 py-3 text-sm text-ink">{info}</div>
      )}

      {/* ── Step 1: Connect ───────────────────────────────────────────────── */}
      <section className="wb-card wb-card-pad space-y-3">
        <h3 className="text-sm font-semibold text-ink">1 — Connect GitHub</h3>
        <p className="text-xs text-ink-muted">
          Redirects through GitHub OAuth. On success you return here with <code>?status=ok</code>.
        </p>
        <button
          type="button"
          className="wb-button"
          disabled={!envReady || busy === "connect"}
          onClick={connect}
        >
          {busy === "connect" ? "Redirecting…" : "Connect GitHub"}
        </button>
      </section>

      {/* ── Step 2: Installations ─────────────────────────────────────────── */}
      <section className="wb-card wb-card-pad space-y-3">
        <h3 className="text-sm font-semibold text-ink">2 — My installations</h3>
        <button
          type="button"
          className="wb-button"
          disabled={!envReady || busy === "installations"}
          onClick={loadInstallations}
        >
          {busy === "installations" ? "Loading…" : installations.length > 0 ? "Refresh installations" : "List installations"}
        </button>
        {installations.length > 0 && (
          <ul className="divide-y divide-border/50 text-sm">
            {installations.map((inst) => (
              <li
                key={inst.external_id}
                className={`flex items-center justify-between py-2 ${selectedInstallation === inst.external_id ? "font-medium" : ""}`}
              >
                <span className="flex items-center gap-2">
                  <span className="font-medium">{inst.account_login}</span>
                  <span className="text-ink-muted">({inst.account_type})</span>
                  <code className="rounded bg-mint-100 px-1 text-xs">{inst.external_id}</code>
                  {selectedInstallation === inst.external_id && (
                    <span className="rounded bg-mint-200 px-1.5 py-0.5 text-xs text-mint-900">selected</span>
                  )}
                </span>
                <button
                  type="button"
                  className="wb-button"
                  disabled={busy === "repos" && selectedInstallation === inst.external_id}
                  onClick={() => loadRepos(inst.external_id)}
                >
                  {busy === "repos" && selectedInstallation === inst.external_id ? "Loading…" : "See repos"}
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      {/* ── Step 3: Repos ─────────────────────────────────────────────────── */}
      <section className="wb-card wb-card-pad space-y-3">
        <h3 className="text-sm font-semibold text-ink">3 — Linkable repositories</h3>
        {selectedInstallation ? (
          <p className="text-xs text-ink-muted">
            Showing repos under{" "}
            <span className="font-medium text-ink">{selectedInstallationLogin}</span>{" "}
            <code className="rounded bg-mint-100 px-1 text-xs">{selectedInstallation}</code>.
          </p>
        ) : (
          <p className="text-xs text-ink-muted">Select an installation above first.</p>
        )}
        {repos.length > 0 && (
          <ul className="divide-y divide-border/50 text-sm">
            {repos.map((r) => {
              const alreadyLinked = links.some((l) => l.repo_id === r.repo_id);
              return (
                <li key={r.repo_id} className="flex items-center justify-between py-2">
                  <span className="flex items-center gap-2">
                    <span className="font-medium">{r.full_name}</span>
                    <code className="rounded bg-mint-100 px-1 text-xs">{r.repo_id}</code>
                    {r.private && <span className="text-xs text-ink-muted">private</span>}
                    {r.admin && <span className="text-xs text-mint-900">admin</span>}
                    {alreadyLinked && (
                      <span className="rounded bg-mint-200 px-1.5 py-0.5 text-xs text-mint-900">linked</span>
                    )}
                  </span>
                  <button
                    type="button"
                    className="wb-button"
                    disabled={!projectId || busy === `link:${r.repo_id}` || alreadyLinked}
                    title={!projectId ? "Pick a project in step 4 first" : alreadyLinked ? "Already linked" : undefined}
                    onClick={() => linkRepo(r)}
                  >
                    {busy === `link:${r.repo_id}` ? "Linking…" : alreadyLinked ? "Linked" : "Link to project"}
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {/* ── Step 4: Project repo-links ────────────────────────────────────── */}
      <section className="wb-card wb-card-pad space-y-3">
        <h3 className="text-sm font-semibold text-ink">4 — Project repo-links</h3>

        <div className="flex gap-2 items-end flex-wrap">
          <label className="flex-1 min-w-56">
            <span className="text-xs text-ink-muted">Project</span>
            {projects.length > 0 ? (
              <select
                className="wb-input w-full text-sm"
                value={projectId}
                onChange={(e) => handleProjectChange(e.target.value)}
              >
                <option value="">— pick a project —</option>
                {projects.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            ) : (
              <input
                className="wb-input w-full font-mono text-sm"
                value={projectId}
                onChange={(e) => handleProjectChange(e.target.value)}
                placeholder="UUID (projects not loaded yet)"
              />
            )}
          </label>

          {projects.length === 0 && (
            <button
              type="button"
              className="wb-button"
              disabled={!envReady || busy === "projects"}
              onClick={loadProjects}
            >
              {busy === "projects" ? "Loading…" : "Load projects"}
            </button>
          )}

          <button
            type="button"
            className="wb-button"
            disabled={!envReady || !projectId || busy === "links"}
            onClick={() => loadLinks()}
          >
            {busy === "links" ? "Loading…" : "Refresh links"}
          </button>
        </div>

        {links.length > 0 && (
          <ul className="divide-y divide-border/50 text-sm">
            {links.map((l) => (
              <li key={l.id} className="flex items-center justify-between py-2">
                <span className="flex items-center gap-2">
                  <span className="font-medium">{l.repo_full_name}</span>
                  <code className="rounded bg-mint-100 px-1 text-xs">{l.repo_id}</code>
                </span>
                <span className="text-xs text-ink-muted">{l.created_at}</span>
              </li>
            ))}
          </ul>
        )}

        {projectId && links.length === 0 && busy !== "links" && (
          <p className="text-xs text-ink-muted">No linked repositories for this project yet.</p>
        )}
      </section>
    </div>
  );
}
