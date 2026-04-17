import { useEffect, useState } from "react";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

const getWorkbenchState = useWorkbenchStore.getState;

type OrganizationRow = {
  id: string;
  name: string;
  isAdministrator: boolean;
};

export function AppWorkspacePage() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const setOrganizationId = useWorkbenchStore((s) => s.setOrganizationId);

  const [orgs, setOrgs] = useState<OrganizationRow[]>([]);
  const [loadState, setLoadState] = useState<"idle" | "loading" | "ok" | "err">("idle");
  const [loadErr, setLoadErr] = useState("");
  const [manualOpen, setManualOpen] = useState(false);
  const [local, setLocal] = useState(organizationId);

  useEffect(() => {
    setLocal(organizationId);
  }, [organizationId]);

  useEffect(() => {
    if (!bearerToken.trim()) {
      setOrgs([]);
      setLoadState("idle");
      setLoadErr("");
      return;
    }

    let cancelled = false;
    void (async () => {
      setLoadState("loading");
      setLoadErr("");
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/me/organizations",
        bearerToken,
        withOrgHeader: false,
      });
      if (cancelled) {
        return;
      }
      if (!res.ok) {
        setLoadState("err");
        setLoadErr(apiErrorMessage(res));
        setOrgs([]);
        return;
      }
      const body = res.json as { organizations?: unknown };
      const raw = Array.isArray(body.organizations) ? body.organizations : [];
      const list: OrganizationRow[] = [];
      for (const item of raw) {
        if (!item || typeof item !== "object") {
          continue;
        }
        const o = item as Record<string, unknown>;
        if (typeof o.id === "string" && typeof o.name === "string") {
          list.push({
            id: o.id,
            name: o.name,
            isAdministrator: o.isAdministrator === true,
          });
        }
      }
      setOrgs(list);
      setLoadState("ok");

      const currentOrg = getWorkbenchState().organizationId.trim();
      if (list.length === 1 && !currentOrg) {
        setOrganizationId(list[0].id);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [bearerToken, useProxy, apiBaseUrl, setOrganizationId]);

  const selectedInList =
    organizationId.trim() === "" ? true : orgs.some((o) => o.id === organizationId.trim());

  function saveManual(e: React.FormEvent) {
    e.preventDefault();
    setOrganizationId(local.trim());
  }

  function selectOrg(id: string) {
    setOrganizationId(id);
    setLocal(id);
  }

  return (
    <div className="max-w-xl space-y-6">
      <p className="text-sm text-ink-secondary">
        Org-scoped API routes send <code className="rounded bg-surface-secondary px-1">X-Organization-Id</code>
        . After you sign in, your organizations are loaded from{" "}
        <code className="rounded bg-surface-secondary px-1">GET /v1/me/organizations</code> (one
        &quot;Personal&quot; org is created when you sign up or log in for the first time in this
        service).
      </p>

      {!bearerToken.trim() ? (
        <div className="rounded-md border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-950">
          Sign in under <span className="font-medium">Account</span> to load your organizations.
        </div>
      ) : null}

      {bearerToken.trim() && loadState === "loading" ? (
        <p className="text-sm text-ink-secondary">Loading organizations…</p>
      ) : null}

      {loadState === "err" ? (
        <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">
          {loadErr}
        </div>
      ) : null}

      {loadState === "ok" && orgs.length === 0 ? (
        <p className="text-sm text-ink-secondary">
          No organizations returned. Use manual entry below or check the API / database.
        </p>
      ) : null}

      {orgs.length > 0 ? (
        <fieldset className="wb-card wb-card-pad space-y-3 border-0">
          <legend className="px-1 text-sm font-semibold text-ink-secondary">Your organizations</legend>
          <ul className="space-y-2">
            {orgs.map((o) => (
              <li key={o.id}>
                <label className="flex cursor-pointer items-start gap-3 rounded-md border border-transparent px-2 py-2 hover:bg-surface has-[:checked]:border-mint-400 has-[:checked]:bg-mint-200/60">
                  <input
                    type="radio"
                    name="workspace-org"
                    className="mt-1"
                    checked={organizationId.trim() === o.id}
                    onChange={() => selectOrg(o.id)}
                  />
                  <span className="min-w-0 flex-1">
                    <span className="font-medium text-ink">{o.name}</span>
                    {o.isAdministrator ? (
                      <span className="ml-2 text-xs font-medium text-primary">Admin</span>
                    ) : null}
                    <span className="mt-0.5 block font-mono text-xs text-ink-muted">{o.id}</span>
                  </span>
                </label>
              </li>
            ))}
          </ul>
        </fieldset>
      ) : null}

      {organizationId.trim() && !selectedInList && loadState === "ok" ? (
        <div className="rounded-md border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-950">
          The saved organization id is not in your current list. It may be stale — pick one above or
          update manually.
        </div>
      ) : null}

      <div className="wb-callout wb-callout-pad">
        <button
          type="button"
          className="text-sm font-medium text-mint-900 hover:underline"
          onClick={() => setManualOpen((v) => !v)}
        >
          {manualOpen ? "Hide" : "Show"} manual organization UUID
        </button>
        {manualOpen ? (
          <form onSubmit={saveManual} className="mt-3 space-y-3">
            <p className="text-xs text-ink-secondary">
              For debugging or multi-tenant setups when you already know the UUID.
            </p>
            <input
              className="w-full rounded-md border border-border-strong px-3 py-2 font-mono text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={local}
              onChange={(e) => setLocal(e.target.value)}
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
              autoComplete="off"
            />
            <button
              type="submit"
              className="rounded-md bg-mint-900 px-4 py-2 text-sm font-medium text-white hover:bg-mint-800"
            >
              Save
            </button>
          </form>
        ) : null}
      </div>
    </div>
  );
}
