import { useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";

import { apiErrorMessage, apiFetch } from "@/lib/api";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import { WbInput, WbSelect } from "@/components/workbench/FormField";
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
  default_branch: string;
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
  const [branchesByLink, setBranchesByLink] = useState<Record<string, string[]>>({});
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

  const loadBranches = useCallback(
    async (link: RepoLinkDTO) => {
      setBusy(`branches:${link.id}`);
      setError(null);
      try {
        const res = await apiFetch({
          ...env,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(link.project_id)}/repository-links/${encodeURIComponent(link.id)}/branches`,
          withOrgHeader: true,
        });
        if (!res.ok) {
          setError(apiErrorMessage(res));
          return;
        }
        const r = res.json as { branches?: string[] } | undefined;
        setBranchesByLink((prev) => ({ ...prev, [link.id]: r?.branches ?? [] }));
      } finally {
        setBusy(null);
      }
    },
    [env],
  );

  const updateBranch = useCallback(
    async (link: RepoLinkDTO, branch: string) => {
      setBusy(`setbranch:${link.id}`);
      setError(null);
      setInfo(null);
      try {
        const res = await apiFetch({
          ...env,
          method: "PATCH",
          path: `/v1/projects/${encodeURIComponent(link.project_id)}/repository-links/${encodeURIComponent(link.id)}/default-branch`,
          withOrgHeader: true,
          body: { branch },
        });
        if (!res.ok) {
          setError(apiErrorMessage(res));
          return;
        }
        setInfo(`Branch updated to "${branch}" for ${link.repo_full_name}`);
        setLinks((prev) => prev.map((l) => (l.id === link.id ? { ...l, default_branch: branch } : l)));
      } finally {
        setBusy(null);
      }
    },
    [env],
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
    <div className="wb-stack">
      <GuidedPageIntro
        title="GitHub OAuth (user)"
        description="Connect your GitHub identity, browse installations and repositories, then link repos to a Naoki project."
        actions={
          <WbButton
            type="button"
            variant="primary"
            disabled={!envReady || busy === "connect"}
            onClick={() => void connect()}
          >
            {busy === "connect" ? "Redirecting…" : "Connect GitHub"}
          </WbButton>
        }
      />

      {!envReady ? (
        <p className="text-sm text-amber-900">
          Set bearer token and organization id in Settings first.
        </p>
      ) : null}
      {error ? <p className="text-sm text-red-800">{error}</p> : null}
      {info ? <p className="text-sm text-ink-secondary">{info}</p> : null}

      <GuidedSection
        title="My installations"
        description="Installations GitHub reports for your connected account."
        divided
        actions={
          <RefreshButton
            loading={busy === "installations"}
            disabled={!envReady}
            label={installations.length > 0 ? "Refresh" : "List installations"}
            onClick={() => void loadInstallations()}
          />
        }
      >
        {installations.length > 0 ? (
          <ul className="divide-y divide-border/50 text-sm">
            {installations.map((inst) => (
              <li
                key={inst.external_id}
                className={`flex flex-wrap items-center justify-between gap-2 py-2 first:pt-0 last:pb-0 ${selectedInstallation === inst.external_id ? "font-medium" : ""}`}
              >
                <span className="flex flex-wrap items-center gap-2">
                  <span className="font-medium">{inst.account_login}</span>
                  <span className="text-ink-muted">({inst.account_type})</span>
                  <code className="text-xs text-ink-muted">{inst.external_id}</code>
                  {selectedInstallation === inst.external_id ? (
                    <span className="text-xs text-mint-900">selected</span>
                  ) : null}
                </span>
                <WbButton
                  type="button"
                  className="shrink-0"
                  disabled={busy === "repos" && selectedInstallation === inst.external_id}
                  onClick={() => void loadRepos(inst.external_id)}
                >
                  {busy === "repos" && selectedInstallation === inst.external_id ? "Loading…" : "See repos"}
                </WbButton>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-sm text-ink-muted">No installations loaded yet.</p>
        )}
      </GuidedSection>

      <GuidedSection
        title="Linkable repositories"
        description={
          selectedInstallation ? (
            <>
              Repos under <span className="font-medium text-ink">{selectedInstallationLogin}</span>{" "}
              <code className="text-xs">{selectedInstallation}</code>
            </>
          ) : (
            "Select an installation above first."
          )
        }
        divided
      >
        {repos.length > 0 ? (
          <ul className="divide-y divide-border/50 text-sm">
            {repos.map((repo) => {
              const alreadyLinked = links.some((link) => link.repo_id === repo.repo_id);
              return (
                <li key={repo.repo_id} className="flex flex-wrap items-center justify-between gap-2 py-2 first:pt-0 last:pb-0">
                  <span className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{repo.full_name}</span>
                    <code className="text-xs text-ink-muted">{repo.repo_id}</code>
                    {repo.private ? <span className="text-xs text-ink-muted">private</span> : null}
                    {repo.admin ? <span className="text-xs text-mint-900">admin</span> : null}
                    {alreadyLinked ? <span className="text-xs text-mint-900">linked</span> : null}
                  </span>
                  <WbButton
                    type="button"
                    className="shrink-0"
                    disabled={!projectId || busy === `link:${repo.repo_id}` || alreadyLinked}
                    title={!projectId ? "Pick a project below first" : alreadyLinked ? "Already linked" : undefined}
                    onClick={() => void linkRepo(repo)}
                  >
                    {busy === `link:${repo.repo_id}` ? "Linking…" : alreadyLinked ? "Linked" : "Link to project"}
                  </WbButton>
                </li>
              );
            })}
          </ul>
        ) : (
          <p className="text-sm text-ink-muted">No repositories loaded yet.</p>
        )}
      </GuidedSection>

      <GuidedSection
        title="Project repo-links"
        description="Pick a project to link repositories and view existing links."
        divided
        actions={
          <>
            {projects.length === 0 ? (
              <RefreshButton
                loading={busy === "projects"}
                disabled={!envReady}
                label="Load projects"
                onClick={() => void loadProjects()}
              />
            ) : null}
            <RefreshButton
              loading={busy === "links"}
              disabled={!envReady || !projectId}
              label="Refresh links"
              onClick={() => void loadLinks()}
            />
          </>
        }
      >
        <div className="flex max-w-xl flex-wrap items-end gap-2">
          <label className="min-w-56 flex-1 space-y-1">
            <span className="text-xs text-ink-muted">Project</span>
            {projects.length > 0 ? (
              <WbSelect className="text-sm" value={projectId} onChange={(e) => handleProjectChange(e.target.value)}>
                <option value="">— pick a project —</option>
                {projects.map((project) => (
                  <option key={project.id} value={project.id}>
                    {project.name}
                  </option>
                ))}
              </WbSelect>
            ) : (
              <WbInput
                className="font-mono text-sm"
                value={projectId}
                onChange={(e) => handleProjectChange(e.target.value)}
                placeholder="UUID (projects not loaded yet)"
              />
            )}
          </label>
        </div>

        {links.length > 0 ? (
          <ul className="divide-y divide-border/50 text-sm">
            {links.map((link) => {
              const linkBranches = branchesByLink[link.id];
              const loadingBranches = busy === `branches:${link.id}`;
              const savingBranch = busy === `setbranch:${link.id}`;
              return (
                <li key={link.id} className="flex flex-wrap items-start justify-between gap-3 py-3 first:pt-0 last:pb-0">
                  <span className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{link.repo_full_name}</span>
                    <code className="text-xs text-ink-muted">{link.repo_id}</code>
                  </span>
                  <span className="flex flex-wrap items-center gap-2">
                    {linkBranches ? (
                      <label className="flex items-center gap-1">
                        <span className="text-xs text-ink-muted">Branch:</span>
                        <WbSelect
                          className="text-xs"
                          value={link.default_branch}
                          disabled={savingBranch}
                          onChange={(e) => void updateBranch(link, e.target.value)}
                        >
                          {linkBranches.map((b) => (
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
                          disabled={loadingBranches}
                          onClick={() => void loadBranches(link)}
                        >
                          {loadingBranches ? "Loading…" : "Change branch"}
                        </WbButton>
                      </span>
                    )}
                    <span className="text-xs text-ink-muted">{link.created_at}</span>
                  </span>
                </li>
              );
            })}
          </ul>
        ) : projectId && busy !== "links" ? (
          <p className="text-sm text-ink-muted">No linked repositories for this project yet.</p>
        ) : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>OAuth flow notes</summary>
        <p className="mt-3 text-sm text-ink-muted">
          Redirects through GitHub OAuth. On success you return here with <code>?status=ok</code>.
        </p>
      </details>
    </div>
  );
}
