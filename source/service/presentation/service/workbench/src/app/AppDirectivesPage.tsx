import { useCallback, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput, WbSelect, WbTextarea } from "@/components/workbench/FormField";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import {
  DirectiveRelForm,
  emptyDirectiveRel,
} from "@/components/catalog/DirectiveRelForm";
import { DIRECTIVE_KINDS } from "@/app/types";
import { parseDirectives } from "@/lib/catalogParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useOrgAgents } from "@/lib/useOrgAgents";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

export function AppDirectivesPage() {
  const [searchParams] = useSearchParams();
  const projectFilter = searchParams.get("projectId") ?? "";

  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();
  const { agents } = useOrgAgents();

  const [kind, setKind] = useState<string>("RULE");
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [content, setContent] = useState("");
  const [rel, setRel] = useState(emptyDirectiveRel);
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const canLoad = signedIn && orgReady;

  const loadDirectives = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/directives",
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseDirectives(res.json);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items: directives, status, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadDirectives,
  });

  const filtered = useMemo(() => {
    if (!projectFilter) return directives;
    return directives.filter((d) => d.rel.projects.includes(projectFilter));
  }, [directives, projectFilter]);

  async function createDirective(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) {
      setCreateMsg("Sign in and pick an organization.");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const body: Record<string, unknown> = {
      kind,
      name: name.trim(),
      content: content.trim(),
    };
    if (description.trim()) {
      body.description = description.trim();
    }
    const hasRel =
      rel.agents.length > 0 ||
      rel.projects.length > 0 ||
      rel.repositories.length > 0 ||
      rel.globs.length > 0 ||
      rel.jobKinds.length > 0;
    if (hasRel) {
      body.rel = rel;
    }
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/directives",
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body,
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    setCreateMsg(`Created directive "${name.trim()}".`);
    setName("");
    setDescription("");
    setContent("");
    setRel(emptyDirectiveRel());
    await refresh();
  }

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Directives"
        description={
          projectFilter ? (
            <>
              Filtered to project <code className="text-xs">{projectFilter}</code>.{" "}
              <Link to="/app/directives" className="text-primary hover:underline">
                Show all
              </Link>
            </>
          ) : (
            "Organization directives with optional rel matching (agents, projects, repos, globs, job kinds)."
          )
        }
      />

      <GuidedSection title="New directive" divided>
        <form className="grid max-w-3xl gap-4" onSubmit={(e) => void createDirective(e)}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Kind" htmlFor="directive-kind">
              <WbSelect id="directive-kind" value={kind} onChange={(e) => setKind(e.target.value)}>
                {DIRECTIVE_KINDS.map((k) => (
                  <option key={k} value={k}>
                    {k}
                  </option>
                ))}
              </WbSelect>
            </FormField>
            <FormField label="Name" htmlFor="directive-name">
              <WbInput
                id="directive-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
            </FormField>
          </div>
          <FormField label="Description" htmlFor="directive-description">
            <WbInput
              id="directive-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </FormField>
          <FormField label="Content" htmlFor="directive-content">
            <WbTextarea
              id="directive-content"
              value={content}
              onChange={(e) => setContent(e.target.value)}
              rows={5}
              required
            />
          </FormField>
          <div>
            <p className="mb-3 text-xs font-medium text-ink-muted">Matching (rel)</p>
            <DirectiveRelForm value={rel} onChange={setRel} agents={agents} />
          </div>
          <WbButton type="submit" disabled={createBusy} variant="primary" className="w-fit">
            {createBusy ? "Creating…" : "Create directive"}
          </WbButton>
        </form>
        {createMsg ? (
          <p className="text-sm text-ink-secondary" role="status">
            {createMsg}
          </p>
        ) : null}
      </GuidedSection>

      <GuidedSection
        title="Directives"
        actions={
          <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
        }
      >
        <AsyncFeedback
          canLoad={canLoad}
          gate={<SessionGate requirement="org" />}
          status={status}
          error={error}
          empty={
            filtered.length === 0 ? (
              <p className="text-sm text-ink-secondary">No directives yet.</p>
            ) : undefined
          }
        />

        {filtered.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Kind</th>
                <th>Name</th>
                <th>Projects</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {filtered.map((d) => (
                <tr key={d.id}>
                  <td className="text-ink-secondary">{d.kind}</td>
                  <td className="font-medium text-ink">{d.name}</td>
                  <td className="text-ink-muted">
                    {d.rel.projects.length > 0 ? d.rel.projects.length : "—"}
                  </td>
                  <td className="text-right">
                    <Link
                      to={`/app/directives/${encodeURIComponent(d.id)}`}
                      className="font-medium text-primary hover:underline"
                    >
                      Open
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ) : null}
      </GuidedSection>
    </div>
  );
}
