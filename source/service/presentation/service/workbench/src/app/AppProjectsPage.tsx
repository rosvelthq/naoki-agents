import { useCallback, useState } from "react";
import { Link, useNavigate } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { Callout } from "@/components/workbench/Callout";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput } from "@/components/workbench/FormField";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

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
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();

  const [projectName, setProjectName] = useState("Workbench project");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);
  const [openId, setOpenId] = useState("");

  const canList = signedIn && orgReady;

  const loadProjects = useCallback(async () => {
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
      throw new Error(apiErrorMessage(res));
    }
    return parseProjectChunk(res.json);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items: projects, status, error, refresh, loading } = useAsyncList({
    enabled: canList,
    load: loadProjects,
  });

  async function createProject(e: React.FormEvent) {
    e.preventDefault();
    if (!canList) {
      setCreateMsg("Sign in and pick an organization in the workspace bar.");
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
      `Created “${String(body.name ?? projectName)}” (id: ${newId || "—"}, tracker: ${alias || "—"}).`,
    );
    await refresh();
  }

  function openProject(e: React.FormEvent) {
    e.preventDefault();
    const id = openId.trim();
    if (!id) return;
    navigate(`/app/projects/${encodeURIComponent(id)}`);
  }

  const listMissingProjectIds = projects.length > 0 && projects.some((p) => !p.id);

  const listGate = !signedIn ? (
    <SessionGate requirement="bearer" />
  ) : !orgReady ? (
    <SessionGate requirement="org" />
  ) : null;

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Projects"
        description="Org-scoped — bearer and X-Organization-Id come from the workspace bar."
      />

      <GuidedSection title="New project" divided>
        <form
          className="flex max-w-md flex-col gap-4 sm:flex-row sm:items-end"
          onSubmit={(e) => void createProject(e)}
        >
          <FormField label="Name" htmlFor="p-name" className="min-w-0 flex-1">
            <WbInput
              id="p-name"
              value={projectName}
              onChange={(e) => setProjectName(e.target.value)}
              required
            />
          </FormField>
          <WbButton type="submit" disabled={createBusy} variant="primary" className="shrink-0">
            {createBusy ? "Creating…" : "Create"}
          </WbButton>
        </form>
        {createMsg ? (
          <p className="text-sm text-ink-secondary" role="status">
            {createMsg}
          </p>
        ) : null}
      </GuidedSection>

      <GuidedSection
        title="Your projects"
        actions={
          <RefreshButton loading={loading} disabled={!canList} onClick={() => void refresh()} />
        }
      >
        <AsyncFeedback
          canLoad={canList}
          gate={listGate}
          status={status}
          error={error}
          empty={
            projects.length === 0 ? (
              <p className="text-sm text-ink-secondary">No projects yet.</p>
            ) : undefined
          }
        />

        {listMissingProjectIds ? (
          <Callout tone="warning" title="Missing project ids">
            List items lack <code className="rounded bg-amber-100/80 px-1">id</code> — use open by UUID below
            or rebuild the API.
          </Callout>
        ) : null}

        {projects.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Name</th>
                <th>Repos</th>
                <th>Id</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {projects.map((p, idx) => (
                <tr key={p.id || `name:${p.name}:${idx}`}>
                  <td className="font-medium text-ink">{p.name}</td>
                  <td className="text-ink-secondary">{p.repositories}</td>
                  <td className="max-w-[12rem] truncate font-mono text-xs text-ink-muted">
                    {p.id || "—"}
                  </td>
                  <td className="text-right">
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
          </DataTable>
        ) : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>Open project by UUID</summary>
        <form className="mt-4 flex max-w-lg flex-col gap-4 sm:flex-row sm:items-end" onSubmit={openProject}>
          <FormField label="Project UUID" htmlFor="open-pid" className="min-w-0 flex-1">
            <WbInput
              id="open-pid"
              className="font-mono text-sm"
              value={openId}
              onChange={(e) => setOpenId(e.target.value)}
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
            />
          </FormField>
          <WbButton type="submit" variant="primary" className="shrink-0">
            Open
          </WbButton>
        </form>
      </details>
    </div>
  );
}
