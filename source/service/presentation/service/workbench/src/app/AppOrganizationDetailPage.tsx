import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";

import { FormField, WbInput } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { ImageManager } from "@/components/workbench/ImageManager";
import { KeyValueGrid } from "@/components/workbench/KeyValueGrid";
import { WbButton } from "@/components/workbench/WbButton";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import type { OrgRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";

function isOrg(json: unknown): json is OrgRow {
  if (!json || typeof json !== "object") return false;
  const o = json as Record<string, unknown>;
  return typeof o.id === "string" && typeof o.name === "string";
}

function parseOrg(json: unknown): OrgRow | null {
  if (!isOrg(json)) return null;
  const o = json as Record<string, unknown>;
  return {
    id: o.id as string,
    name: o.name as string,
    namespace: typeof o.namespace === "string" ? o.namespace : "",
    creatorAccountId: typeof o.creatorAccountId === "string" ? o.creatorAccountId : "",
  };
}

export function AppOrganizationDetailPage() {
  const { orgId = "" } = useParams();
  const navigate = useNavigate();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const [org, setOrg] = useState<OrgRow | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [editName, setEditName] = useState("");
  const [editBusy, setEditBusy] = useState(false);
  const [editMsg, setEditMsg] = useState<string | null>(null);

  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteMsg, setDeleteMsg] = useState<string | null>(null);

  const loadOrg = useCallback(async () => {
    setLoading(true);
    setError(null);
    if (!bearerToken.trim()) {
      setError("Sign in first.");
      setLoading(false);
      return;
    }
    if (!orgId.trim()) {
      setError("Missing organization id.");
      setLoading(false);
      return;
    }
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/organizations",
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      setError(apiErrorMessage(res));
      setOrg(null);
      setLoading(false);
      return;
    }
    const parsed = parseOrg(res.json);
    if (!parsed) {
      setError("Unexpected response.");
      setLoading(false);
      return;
    }
    setOrg(parsed);
    setEditName(parsed.name);
    setLoading(false);
  }, [orgId, useProxy, apiBaseUrl, bearerToken]);

  useEffect(() => {
    void loadOrg();
  }, [loadOrg]);

  async function updateOrg(e: React.FormEvent) {
    e.preventDefault();
    if (!bearerToken.trim()) return;
    setEditBusy(true);
    setEditMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: "/v1/organizations",
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
      body: { name: editName.trim() },
    });
    setEditBusy(false);
    if (!res.ok) {
      setEditMsg(apiErrorMessage(res));
      return;
    }
    setEditMsg("Updated.");
    await loadOrg();
  }

  async function deleteOrg() {
    if (!window.confirm("Delete this organization? This cannot be undone.")) return;
    setDeleteBusy(true);
    setDeleteMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: "/v1/organizations",
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
    });
    setDeleteBusy(false);
    if (!res.ok) {
      setDeleteMsg(apiErrorMessage(res));
      return;
    }
    const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
    const warning = typeof body.warning === "string" ? body.warning : "";
    if (warning) {
      setDeleteMsg(`Deleted with warning: ${warning}`);
    } else {
      navigate("/app/organizations");
    }
  }

  if (loading) return <p className="text-sm text-ink-secondary">Loading organization…</p>;
  if (error) return <p className="text-sm text-red-700">{error}</p>;
  if (!org) return null;

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Organizations", to: "/app/organizations" },
          { label: org.name, current: true },
        ]}
      />

      <GuidedPageIntro
        title={org.name}
        description={<code className="text-xs">{org.id}</code>}
        actions={
          <div className="flex flex-wrap gap-4">
            <Link
              to={`/app/organizations/${encodeURIComponent(orgId)}/members`}
              className="text-sm font-medium text-primary hover:underline"
            >
              Members →
            </Link>
            <Link to="/app/billing" className="text-sm font-medium text-primary hover:underline">
              Billing →
            </Link>
          </div>
        }
      />

      <GuidedSection title="Details" divided>
        <KeyValueGrid
          rows={[
            { label: "Namespace", value: <span className="font-mono text-sm">{org.namespace || "—"}</span> },
            {
              label: "Creator",
              value: <span className="font-mono text-xs">{org.creatorAccountId || "—"}</span>,
            },
          ]}
        />
      </GuidedSection>

      <ImageManager
        title="Logo"
        description="Organization logo, served as a short-lived signed URL (D-27)."
        basePath="/v1/organizations/logo"
        withOrgHeader
        organizationId={orgId}
        shape="square"
      />

      <GuidedSection title="Rename" divided>
        <form className="flex max-w-md flex-col gap-4 sm:flex-row sm:items-end" onSubmit={(e) => void updateOrg(e)}>
          <FormField label="Name" htmlFor="org-edit-name" className="min-w-0 flex-1">
            <WbInput id="org-edit-name" value={editName} onChange={(e) => setEditName(e.target.value)} required />
          </FormField>
          <WbButton type="submit" disabled={editBusy} variant="primary" className="shrink-0">
            {editBusy ? "Saving…" : "Save"}
          </WbButton>
        </form>
        {editMsg ? <p className="text-sm text-ink-secondary">{editMsg}</p> : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary className="text-red-800">Delete organization</summary>
        <p className="mt-3 leading-relaxed">
          Permanent. Organizations with active projects cannot be deleted.
        </p>
        <WbButton
          type="button"
          disabled={deleteBusy}
          onClick={() => void deleteOrg()}
          variant="destructive"
          className="mt-4"
        >
          {deleteBusy ? "Deleting…" : "Delete organization"}
        </WbButton>
        {deleteMsg ? <p className="mt-2">{deleteMsg}</p> : null}
      </details>
    </div>
  );
}
