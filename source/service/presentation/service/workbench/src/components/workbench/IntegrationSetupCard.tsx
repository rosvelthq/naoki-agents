import { useCallback, useEffect, useMemo, useState } from "react";

import { WbButton } from "@/components/workbench/WbButton";
import { WbSelect } from "@/components/workbench/FormField";
import type { IntegrationSetupCard as IntegrationSetupCardModel } from "@/lib/chatCards";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import type { RepoLinkRow } from "@/app/types";

type ApiEnv = {
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

type Props = {
  card: IntegrationSetupCardModel;
  env: ApiEnv;
  disabled?: boolean;
  /** Optional task/ticket context. When present, values can be saved to just
   * this task (a variable overlay) instead of the whole project. */
  ticket?: { ticketId: string };
  onDismiss: () => void;
};

type ProjectOption = { id: string; name: string };

// The variable's value target. Integration keys are runtime secrets by default.
const VALUE_TARGET = "runtime";

/**
 * IntegrationSetupCard renders the environment variables an integration needs
 * (discovered by the assistant via web research) and lets the user fill in the
 * values and save them — to the whole project, or only to the current task for
 * testing when a task context is available.
 */
export function IntegrationSetupCard({ card, env, disabled, ticket, onDismiss }: Props) {
  const [projects, setProjects] = useState<ProjectOption[]>([]);
  const [projectId, setProjectId] = useState("");
  const [repoLinks, setRepoLinks] = useState<RepoLinkRow[]>([]);
  const [repositoryId, setRepositoryId] = useState("");
  const [values, setValues] = useState<Record<string, string>>({});
  const [scope, setScope] = useState<"project" | "task">(ticket ? "task" : "project");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);

  const locked = disabled || busy || done !== null;

  const loadProjects = useCallback(async () => {
    const res = await apiFetch({
      ...env,
      method: "GET",
      path: "/v1/projects?limit=100",
      withOrgHeader: true,
    });
    if (!res.ok) {
      setError(apiErrorMessage(res));
      return;
    }
    const o = res.json as { items?: Array<Record<string, unknown>> } | undefined;
    const items = Array.isArray(o?.items) ? o.items : [];
    const opts: ProjectOption[] = items
      .filter((it) => typeof it.id === "string" && typeof it.name === "string")
      .map((it) => ({ id: it.id as string, name: it.name as string }));
    setProjects(opts);
    if (opts.length > 0) {
      setProjectId((prev) => prev || opts[0].id);
    }
  }, [env]);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  const loadRepos = useCallback(async () => {
    if (!projectId) {
      setRepoLinks([]);
      setRepositoryId("");
      return;
    }
    const res = await apiFetch({
      ...env,
      method: "GET",
      path: `/v1/projects/${encodeURIComponent(projectId)}/repository-links`,
      withOrgHeader: true,
    });
    if (!res.ok) {
      setError(apiErrorMessage(res));
      return;
    }
    const o = res.json as { links?: RepoLinkRow[] } | undefined;
    const links = (o?.links ?? []).filter((l) => l.repository_id);
    setRepoLinks(links);
    setRepositoryId(links.length > 0 ? links[0].repository_id : "");
  }, [env, projectId]);

  useEffect(() => {
    void loadRepos();
  }, [loadRepos]);

  const requiredNames = useMemo(
    () => card.variables.filter((v) => v.required).map((v) => v.name),
    [card.variables],
  );

  async function handleSave() {
    if (locked) {
      return;
    }
    if (!projectId || !repositoryId) {
      setError("Pick a project and repository first.");
      return;
    }
    const missing = requiredNames.filter((n) => !(values[n] ?? "").trim());
    if (missing.length > 0) {
      setError(`Fill in required values: ${missing.join(", ")}.`);
      return;
    }
    const filled = card.variables.filter((v) => (values[v.name] ?? "").trim() !== "");
    if (filled.length === 0) {
      setError("Enter at least one value.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      for (const v of filled) {
        const value = values[v.name].trim();
        const path =
          scope === "task" && ticket
            ? `/v1/tickets/${encodeURIComponent(ticket.ticketId)}/variable-overlays/${encodeURIComponent(repositoryId)}/${encodeURIComponent(v.name)}`
            : `/v1/projects/${encodeURIComponent(projectId)}/repositories/${encodeURIComponent(repositoryId)}/variables/${encodeURIComponent(v.name)}`;
        const res = await apiFetch({
          ...env,
          method: "PUT",
          path,
          withOrgHeader: true,
          body: { value, sensitive: true, value_target: VALUE_TARGET },
        });
        if (!res.ok) {
          throw new Error(apiErrorMessage(res));
        }
      }
      setDone(
        scope === "task"
          ? `Saved ${filled.length} variable(s) to this task for testing.`
          : `Saved ${filled.length} variable(s) to the project.`,
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  if (done) {
    return (
      <div className="wb-chat-canvas wb-chat-canvas-done" role="group" aria-label="Integration configured">
        <p className="wb-chat-canvas-done-title">{card.name} keys saved</p>
        <p className="wb-chat-canvas-desc">{done}</p>
      </div>
    );
  }

  return (
    <div className="wb-chat-canvas" role="group" aria-label={`Set up ${card.name}`}>
      <header className="wb-chat-canvas-head">
        <p className="wb-chat-canvas-name">Connect {card.name}</p>
        <p className="wb-chat-canvas-desc">
          {card.name} needs the keys below. Add them to your project, or just to a task to test.
          {card.docsUrl ? (
            <>
              {" "}
              <a href={card.docsUrl} target="_blank" rel="noreferrer">
                Where to find them
              </a>
              .
            </>
          ) : null}
        </p>
      </header>

      <section className="wb-chat-canvas-block">
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <span className="text-xs text-ink-muted">Project</span>
          <WbSelect
            value={projectId}
            disabled={locked || projects.length === 0}
            onChange={(e) => setProjectId(e.target.value)}
            className="w-auto min-w-[14rem] max-w-full"
          >
            {projects.length === 0 ? <option value="">No projects</option> : null}
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </WbSelect>
          <span className="text-xs text-ink-muted">Repository</span>
          <WbSelect
            value={repositoryId}
            disabled={locked || repoLinks.length === 0}
            onChange={(e) => setRepositoryId(e.target.value)}
            className="w-auto min-w-[14rem] max-w-full"
          >
            {repoLinks.length === 0 ? <option value="">Link a repository first</option> : null}
            {repoLinks.map((l) => (
              <option key={l.id} value={l.repository_id}>
                {l.repo_full_name}
              </option>
            ))}
          </WbSelect>
        </div>

        {card.variables.map((v) => (
          <label key={v.name} className="mb-3 block">
            <span className="wb-chat-canvas-section-title block">
              {v.name}
              {v.required ? "" : " (optional)"}
            </span>
            {v.description ? (
              <span className="wb-chat-canvas-desc block">{v.description}</span>
            ) : null}
            <input
              className="wb-chat-canvas-task-title w-full"
              type="password"
              autoComplete="off"
              value={values[v.name] ?? ""}
              disabled={locked}
              placeholder={v.name}
              onChange={(e) => setValues((prev) => ({ ...prev, [v.name]: e.target.value }))}
            />
          </label>
        ))}
      </section>

      <section className="wb-chat-canvas-block">
        <div className="wb-chat-canvas-block-head">
          <h4>Where to save</h4>
        </div>
        <label className="mr-4 inline-flex items-center gap-2">
          <input
            type="radio"
            name="integration-scope"
            checked={scope === "project"}
            disabled={locked}
            onChange={() => setScope("project")}
          />
          <span>Project (shared by every task)</span>
        </label>
        <label className="inline-flex items-center gap-2">
          <input
            type="radio"
            name="integration-scope"
            checked={scope === "task"}
            disabled={locked || !ticket}
            onChange={() => setScope("task")}
          />
          <span>{ticket ? "Only this task (for testing)" : "Only a task (open a task's session to test)"}</span>
        </label>
      </section>

      {error ? <p className="wb-chat-canvas-error">{error}</p> : null}

      <footer className="wb-chat-canvas-actions">
        <WbButton type="button" variant="ghost" disabled={busy} onClick={onDismiss}>
          Cancel
        </WbButton>
        <WbButton
          type="button"
          variant="primary"
          disabled={locked || !projectId || !repositoryId}
          onClick={() => void handleSave()}
        >
          {busy ? "Saving…" : "Save keys"}
        </WbButton>
      </footer>
    </div>
  );
}
