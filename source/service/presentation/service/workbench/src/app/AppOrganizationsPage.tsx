import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";
import type { OrgRow } from "@/app/types";

function parseMyOrgs(json: unknown): OrgRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  const raw = o.organizations;
  if (!Array.isArray(raw)) return [];
  const out: OrgRow[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const r = item as Record<string, unknown>;
    out.push({
      id: typeof r.id === "string" ? r.id : "",
      name: typeof r.name === "string" ? r.name : "",
      namespace: typeof r.namespace === "string" ? r.namespace : "",
      creatorAccountId: typeof r.creatorAccountId === "string" ? r.creatorAccountId : "",
    });
  }
  return out;
}

export function AppOrganizationsPage() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const [orgName, setOrgName] = useState("");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const [orgs, setOrgs] = useState<OrgRow[]>([]);
  const [listState, setListState] = useState<"idle" | "loading" | "ok" | "err">("idle");
  const [listErr, setListErr] = useState("");

  const loadOrgs = useCallback(async () => {
    if (!bearerToken.trim()) {
      setOrgs([]);
      setListState("idle");
      return;
    }
    setListState("loading");
    setListErr("");
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/me/organizations",
      bearerToken,
      withOrgHeader: false,
    });
    if (!res.ok) {
      setListState("err");
      setListErr(apiErrorMessage(res));
      setOrgs([]);
      return;
    }
    setOrgs(parseMyOrgs(res.json));
    setListState("ok");
  }, [useProxy, apiBaseUrl, bearerToken]);

  useEffect(() => {
    void loadOrgs();
  }, [loadOrgs]);

  async function createOrg(e: React.FormEvent) {
    e.preventDefault();
    if (!bearerToken.trim()) {
      setCreateMsg("Sign in first.");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/organizations",
      bearerToken,
      withOrgHeader: false,
      body: { name: orgName.trim() },
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
    const newId = typeof body.id === "string" ? body.id : "";
    setCreateMsg(`Created organization "${String(body.name ?? orgName)}"${newId ? ` (id: ${newId})` : ""}.`);
    setOrgName("");
    await loadOrgs();
  }

  const canList = Boolean(bearerToken.trim());

  return (
    <div className="space-y-10">
      <section className="wb-card wb-card-pad">
        <h3 className="text-sm font-semibold text-ink-secondary">Create organization</h3>
        <form className="mt-4 grid gap-3 sm:grid-cols-2" onSubmit={(e) => void createOrg(e)}>
          <div className="space-y-1">
            <label className="text-xs font-medium text-ink-secondary" htmlFor="org-name">
              Name
            </label>
            <input
              id="org-name"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={orgName}
              onChange={(e) => setOrgName(e.target.value)}
              required
            />
          </div>
          <div className="sm:col-span-2">
            <button
              type="submit"
              disabled={createBusy}
              className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
            >
              {createBusy ? "Creating…" : "Create organization"}
            </button>
          </div>
        </form>
        {createMsg ? (
          <p className="mt-3 text-sm text-ink-secondary" role="status">{createMsg}</p>
        ) : null}
      </section>

      <section className="wb-card wb-card-pad">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h3 className="text-sm font-semibold text-ink-secondary">Your organizations</h3>
          <button
            type="button"
            onClick={() => void loadOrgs()}
            disabled={!canList || listState === "loading"}
            className="rounded-md border border-border-strong bg-panel px-3 py-1.5 text-sm font-medium text-ink-secondary hover:bg-surface disabled:opacity-50"
          >
            {listState === "loading" ? "Refreshing…" : "Refresh"}
          </button>
        </div>

        {!canList ? (
          <p className="mt-4 text-sm text-amber-900">Sign in to load your organizations.</p>
        ) : null}

        {listState === "err" ? (
          <div className="mt-4 rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-900">{listErr}</div>
        ) : null}

        {canList && listState === "ok" && orgs.length === 0 ? (
          <p className="mt-4 text-sm text-ink-secondary">No organizations yet — create one above.</p>
        ) : null}

        {orgs.length > 0 ? (
          <div className="mt-4 overflow-hidden rounded-md border border-mint-200">
            <table className="min-w-full text-left text-sm">
              <thead className="bg-surface text-xs font-semibold uppercase text-ink-secondary">
                <tr>
                  <th className="px-3 py-2">Name</th>
                  <th className="px-3 py-2">Namespace</th>
                  <th className="px-3 py-2">Id</th>
                  <th className="px-3 py-2" />
                </tr>
              </thead>
              <tbody className="divide-y divide-mint-200">
                {orgs.map((o) => (
                  <tr key={o.id}>
                    <td className="px-3 py-2 font-medium text-ink">{o.name}</td>
                    <td className="px-3 py-2 text-ink-secondary">{o.namespace || "—"}</td>
                    <td className="max-w-[12rem] truncate px-3 py-2 font-mono text-xs text-ink-muted">{o.id}</td>
                    <td className="px-3 py-2 text-right">
                      <Link
                        to={`/app/organizations/${encodeURIComponent(o.id)}`}
                        className="font-medium text-primary hover:underline"
                      >
                        Open
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}
      </section>
    </div>
  );
}
