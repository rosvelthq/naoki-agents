import { useCallback, useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";

import { DirectiveRelForm } from "@/components/catalog/DirectiveRelForm";
import { FormField, WbInput, WbSelect, WbTextarea } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { KeyValueGrid } from "@/components/workbench/KeyValueGrid";
import { WbButton } from "@/components/workbench/WbButton";
import { DIRECTIVE_KINDS, type DirectiveRel, type OrgDirectiveRow } from "@/app/types";
import { parseDirective, parseDirectiveRel } from "@/lib/catalogParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useOrgAgents } from "@/lib/useOrgAgents";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

export function AppDirectiveDetailPage() {
  const { directiveId = "" } = useParams();
  const navigate = useNavigate();
  const { useProxy, apiBaseUrl, bearerToken, organizationId } = useWorkbenchSession();
  const { agents } = useOrgAgents();

  const [directive, setDirective] = useState<OrgDirectiveRow | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [editKind, setEditKind] = useState("RULE");
  const [editName, setEditName] = useState("");
  const [editDescription, setEditDescription] = useState("");
  const [editContent, setEditContent] = useState("");
  const [editRel, setEditRel] = useState<DirectiveRel>({
    agents: [],
    projects: [],
    repositories: [],
    globs: [],
    jobKinds: [],
  });
  const [editBusy, setEditBusy] = useState(false);
  const [editMsg, setEditMsg] = useState<string | null>(null);

  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteMsg, setDeleteMsg] = useState<string | null>(null);

  const loadDirective = useCallback(async () => {
    setLoading(true);
    setError(null);
    if (!bearerToken.trim() || !directiveId.trim()) {
      setError("Missing session or directive id.");
      setLoading(false);
      return;
    }
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/directives/${encodeURIComponent(directiveId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      setError(apiErrorMessage(res));
      setDirective(null);
      setLoading(false);
      return;
    }
    const parsed = parseDirective(res.json);
    if (!parsed) {
      setError("Unexpected response.");
      setLoading(false);
      return;
    }
    setDirective(parsed);
    setEditKind(parsed.kind);
    setEditName(parsed.name);
    setEditDescription(parsed.description);
    setEditContent(parsed.content);
    setEditRel(parsed.rel);
    setLoading(false);
  }, [directiveId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void loadDirective();
  }, [loadDirective]);

  async function updateDirective(e: React.FormEvent) {
    e.preventDefault();
    setEditBusy(true);
    setEditMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/directives/${encodeURIComponent(directiveId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: {
        kind: editKind,
        name: editName.trim(),
        description: editDescription.trim(),
        content: editContent.trim(),
        rel: editRel,
      },
    });
    setEditBusy(false);
    if (!res.ok) {
      setEditMsg(apiErrorMessage(res));
      return;
    }
    const updated = parseDirective(res.json);
    if (updated) {
      setEditRel(parseDirectiveRel(updated.rel));
    }
    setEditMsg("Updated.");
    await loadDirective();
  }

  async function deleteDirective() {
    if (!window.confirm("Delete this directive?")) return;
    setDeleteBusy(true);
    setDeleteMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/directives/${encodeURIComponent(directiveId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setDeleteBusy(false);
    if (!res.ok) {
      setDeleteMsg(apiErrorMessage(res));
      return;
    }
    navigate("/app/directives");
  }

  if (loading) return <p className="text-sm text-ink-secondary">Loading directive…</p>;
  if (error) return <p className="text-sm text-red-700">{error}</p>;
  if (!directive) return null;

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Directives", to: "/app/directives" },
          { label: directive.name, current: true },
        ]}
      />

      <GuidedPageIntro
        title={`${directive.kind}: ${directive.name}`}
        description={<code className="text-xs">{directive.id}</code>}
      />

      <GuidedSection title="Details" divided>
        <KeyValueGrid
          rows={[
            { label: "Created", value: directive.createdAt || "—" },
            { label: "Updated", value: directive.updatedAt || "—" },
          ]}
        />
      </GuidedSection>

      <GuidedSection title="Edit" divided>
        <form className="grid max-w-3xl gap-4" onSubmit={(e) => void updateDirective(e)}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Kind" htmlFor="directive-edit-kind">
              <WbSelect
                id="directive-edit-kind"
                value={editKind}
                onChange={(e) => setEditKind(e.target.value)}
              >
                {DIRECTIVE_KINDS.map((k) => (
                  <option key={k} value={k}>
                    {k}
                  </option>
                ))}
              </WbSelect>
            </FormField>
            <FormField label="Name" htmlFor="directive-edit-name">
              <WbInput
                id="directive-edit-name"
                value={editName}
                onChange={(e) => setEditName(e.target.value)}
                required
              />
            </FormField>
          </div>
          <FormField label="Description" htmlFor="directive-edit-description">
            <WbInput
              id="directive-edit-description"
              value={editDescription}
              onChange={(e) => setEditDescription(e.target.value)}
            />
          </FormField>
          <FormField label="Content" htmlFor="directive-edit-content">
            <WbTextarea
              id="directive-edit-content"
              value={editContent}
              onChange={(e) => setEditContent(e.target.value)}
              rows={8}
              required
            />
          </FormField>
          <div>
            <p className="mb-3 text-xs font-medium text-ink-muted">Matching (rel)</p>
            <DirectiveRelForm value={editRel} onChange={setEditRel} agents={agents} />
          </div>
          <WbButton type="submit" disabled={editBusy} variant="primary" className="w-fit">
            {editBusy ? "Saving…" : "Save"}
          </WbButton>
        </form>
        {editMsg ? <p className="text-sm text-ink-secondary">{editMsg}</p> : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary className="text-red-800">Delete directive</summary>
        <WbButton
          type="button"
          disabled={deleteBusy}
          onClick={() => void deleteDirective()}
          variant="destructive"
          className="mt-4"
        >
          {deleteBusy ? "Deleting…" : "Delete directive"}
        </WbButton>
        {deleteMsg ? <p className="mt-2">{deleteMsg}</p> : null}
      </details>
    </div>
  );
}
