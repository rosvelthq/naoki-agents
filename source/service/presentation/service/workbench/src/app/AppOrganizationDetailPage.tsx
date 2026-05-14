import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";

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
    const path = "/v1/organizations";
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path,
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
    const path = "/v1/organizations";
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path,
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
    const path = "/v1/organizations";
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path,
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
  if (error) return (
    <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">{error}</div>
  );
  if (!org) return null;

  return (
    <div className="space-y-8">
      <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-ink-secondary">
        <Link to="/app/organizations" className="shrink-0 font-medium text-primary hover:underline">
          Organizations
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>/</span>
        <span className="min-w-0 max-w-[min(20rem,55vw)] truncate font-medium text-ink-secondary" aria-current="page">
          {org.name}
        </span>
      </nav>

      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">{org.name}</h1>
        <p className="mt-1 font-mono text-xs text-ink-muted">{org.id}</p>
      </div>

      <section className="wb-card wb-card-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Details</h4>
        <dl className="mt-3 space-y-2 text-sm">
          <div className="flex gap-2">
            <dt className="text-ink-muted">Namespace:</dt>
            <dd className="font-mono text-ink-secondary">{org.namespace || "—"}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="text-ink-muted">Creator:</dt>
            <dd className="font-mono text-xs text-ink-secondary">{org.creatorAccountId || "—"}</dd>
          </div>
        </dl>
      </section>

      <section className="wb-card wb-card-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Update name</h4>
        <form className="mt-3 space-y-3" onSubmit={(e) => void updateOrg(e)}>
          <div className="space-y-1">
            <label className="text-xs font-medium text-ink-secondary" htmlFor="org-edit-name">Name</label>
            <input
              id="org-edit-name"
              className="w-full max-w-md rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={editName}
              onChange={(e) => setEditName(e.target.value)}
              required
            />
          </div>
          <button
            type="submit"
            disabled={editBusy}
            className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
          >
            {editBusy ? "Saving…" : "Save"}
          </button>
        </form>
        {editMsg ? <p className="mt-2 text-sm text-ink-secondary">{editMsg}</p> : null}
      </section>

      <section className="wb-card wb-card-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Members</h4>
        <Link
          to={`/app/organizations/${encodeURIComponent(orgId)}/members`}
          className="mt-2 inline-block text-sm font-medium text-primary hover:underline"
        >
          Manage members →
        </Link>
      </section>

      <section className="wb-card wb-card-pad border-red-200">
        <h4 className="text-sm font-semibold text-red-800">Danger zone</h4>
        <p className="mt-1 text-sm text-ink-secondary">
          Deleting an organization is permanent. Organizations with active projects cannot be deleted.
        </p>
        <button
          type="button"
          disabled={deleteBusy}
          onClick={() => void deleteOrg()}
          className="mt-3 rounded-md border border-red-300 bg-white px-4 py-2 text-sm font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
        >
          {deleteBusy ? "Deleting…" : "Delete organization"}
        </button>
        {deleteMsg ? <p className="mt-2 text-sm text-ink-secondary">{deleteMsg}</p> : null}
      </section>
    </div>
  );
}
