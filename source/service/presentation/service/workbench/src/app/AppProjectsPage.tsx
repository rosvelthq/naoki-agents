import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

type ProjectRow = {
  id: string;
  name: string;
  repositories: number;
};

function parseProjectChunk(json: unknown): ProjectRow[] {
  if (!json || typeof json !== "object") {
    return [];
  }
  const o = json as Record<string, unknown>;
  const raw = o.items;
  if (!Array.isArray(raw)) {
    return [];
  }
  const out: ProjectRow[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") {
      continue;
    }
    const row = item as Record<string, unknown>;
    if (typeof row.name !== "string") {
      continue;
    }
    const id = typeof row.id === "string" ? row.id : "";
    out.push({
      id,
      name: row.name,
      repositories: typeof row.repositories === "number" ? row.repositories : 0,
    });
  }
  return out;
}

export function AppProjectsPage() {
  const navigate = useNavigate();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  const [projectName, setProjectName] = useState("Workbench project");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const [projects, setProjects] = useState<ProjectRow[]>([]);
  const [listState, setListState] = useState<"idle" | "loading" | "ok" | "err">("idle");
  const [listErr, setListErr] = useState("");
  const [manualOpen, setManualOpen] = useState(false);
  const [openId, setOpenId] = useState("");

  const loadProjects = useCallback(async () => {
    if (!bearerToken.trim() || !organizationId.trim()) {
      setProjects([]);
      setListState("idle");
      return;
    }
    setListState("loading");
    setListErr("");
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/projects?limit=100",
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      setListState("err");
      setListErr(apiErrorMessage(res));
      setProjects([]);
      return;
    }
    setProjects(parseProjectChunk(res.json));
    setListState("ok");
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  async function createProject(e: React.FormEvent) {
    e.preventDefault();
    if (!bearerToken.trim() || !organizationId.trim()) {
      setCreateMsg("Sign in and set an organization id first (Account + Workspace).");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/projects",
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { name: projectName.trim() },
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
    const alias = typeof body.trackerAlias === "string" ? body.trackerAlias : "";
    const newId = typeof body.id === "string" ? body.id : "";
    setCreateMsg(
      `Created project “${String(body.name ?? projectName)}” (id: ${newId || "—"}, tracker alias: ${alias || "—"}).`,
    );
    await loadProjects();
  }

  function openProject(e: React.FormEvent) {
    e.preventDefault();
    const id = openId.trim();
    if (!id) {
      return;
    }
    navigate(`/app/projects/${encodeURIComponent(id)}`);
  }

  const canList = Boolean(bearerToken.trim() && organizationId.trim());
  const listMissingProjectIds = projects.length > 0 && projects.some((p) => !p.id);

  return (
    <div className="space-y-10">
      <section className="wb-card wb-card-pad">
        <h3 className="text-sm font-semibold text-ink-secondary">Create project</h3>
        <p className="mt-1 text-sm text-ink-secondary">
          Uses your saved bearer token and organization id.
        </p>
        <form className="mt-4 grid gap-3 sm:grid-cols-2" onSubmit={(e) => void createProject(e)}>
          <div className="space-y-1">
            <label className="text-xs font-medium text-ink-secondary" htmlFor="p-name">
              Name
            </label>
            <input
              id="p-name"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={projectName}
              onChange={(e) => setProjectName(e.target.value)}
              required
            />
          </div>
          <div className="sm:col-span-2">
            <button
              type="submit"
              disabled={createBusy}
              className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
            >
              {createBusy ? "Creating…" : "Create project"}
            </button>
          </div>
        </form>
        {createMsg ? (
          <p className="mt-3 text-sm text-ink-secondary" role="status">
            {createMsg}
          </p>
        ) : null}
      </section>

      <section className="wb-card wb-card-pad">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h3 className="text-sm font-semibold text-ink-secondary">Your projects</h3>
          <button
            type="button"
            onClick={() => void loadProjects()}
            disabled={!canList || listState === "loading"}
            className="rounded-md border border-border-strong bg-panel px-3 py-1.5 text-sm font-medium text-ink-secondary hover:bg-surface disabled:opacity-50"
          >
            {listState === "loading" ? "Refreshing…" : "Refresh"}
          </button>
        </div>
        <p className="mt-1 text-sm text-ink-secondary">
          From <code className="rounded bg-surface-secondary px-1 text-xs">GET /v1/projects</code> — open a
          row to see trackers and tickets.
        </p>

        {!canList ? (
          <p className="mt-4 text-sm text-amber-900">
            Sign in and pick a workspace to load this list.
          </p>
        ) : null}

        {listState === "err" ? (
          <div className="mt-4 rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-900">
            {listErr}
          </div>
        ) : null}

        {listMissingProjectIds ? (
          <div className="mt-4 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-950">
            This API did not include <code className="rounded bg-amber-100/80 px-1">id</code> on list
            items, so <span className="font-medium">Open</span> is disabled. Rebuild or update the
            presentation service so <code className="rounded bg-amber-100/80 px-1">GET /v1/projects</code>{" "}
            returns each project&apos;s <code className="rounded bg-amber-100/80 px-1">id</code>, or use{" "}
            <span className="font-medium">Open project by id</span> below if you know the UUID.
          </div>
        ) : null}

        {canList && listState === "ok" && projects.length === 0 ? (
          <p className="mt-4 text-sm text-ink-secondary">No projects yet — create one above.</p>
        ) : null}

        {projects.length > 0 ? (
          <div className="mt-4 overflow-hidden rounded-md border border-mint-200">
            <table className="min-w-full text-left text-sm">
              <thead className="bg-surface text-xs font-semibold uppercase text-ink-secondary">
                <tr>
                  <th className="px-3 py-2">Name</th>
                  <th className="px-3 py-2">Repos</th>
                  <th className="px-3 py-2">Id</th>
                  <th className="px-3 py-2" />
                </tr>
              </thead>
              <tbody className="divide-y divide-mint-200">
                {projects.map((p, idx) => (
                  <tr key={p.id || `name:${p.name}:${idx}`}>
                    <td className="px-3 py-2 font-medium text-ink">{p.name}</td>
                    <td className="px-3 py-2 text-ink-secondary">{p.repositories}</td>
                    <td className="max-w-[12rem] truncate px-3 py-2 font-mono text-xs text-ink-muted">
                      {p.id || "—"}
                    </td>
                    <td className="px-3 py-2 text-right">
                      {p.id ? (
                        <Link
                          to={`/app/projects/${encodeURIComponent(p.id)}`}
                          className="font-medium text-primary hover:underline"
                        >
                          Open
                        </Link>
                      ) : (
                        <span className="text-ink-subtle">Open</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}
      </section>

      <div className="wb-callout wb-callout-pad">
        <button
          type="button"
          className="text-sm font-medium text-mint-900 hover:underline"
          onClick={() => setManualOpen((v) => !v)}
        >
          {manualOpen ? "Hide" : "Open project by id"} (advanced)
        </button>
        {manualOpen ? (
          <form className="mt-3 flex flex-wrap items-end gap-3" onSubmit={openProject}>
            <div className="min-w-[16rem] flex-1 space-y-1">
              <label className="text-xs font-medium text-ink-secondary" htmlFor="open-pid">
                Project UUID
              </label>
              <input
                id="open-pid"
                className="w-full rounded-md border border-border-strong px-3 py-2 font-mono text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
                value={openId}
                onChange={(e) => setOpenId(e.target.value)}
                placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
              />
            </div>
            <button
              type="submit"
              className="rounded-md bg-mint-900 px-4 py-2 text-sm font-medium text-white hover:bg-mint-800"
            >
              Open
            </button>
          </form>
        ) : null}
      </div>
    </div>
  );
}
