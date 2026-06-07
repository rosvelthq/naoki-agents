import { useCallback, useState } from "react";
import { Link } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput } from "@/components/workbench/FormField";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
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
  const { useProxy, apiBaseUrl, bearerToken, signedIn } = useWorkbenchSession();
  const [orgName, setOrgName] = useState("");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const loadOrgs = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/me/organizations",
      bearerToken,
      withOrgHeader: false,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseMyOrgs(res.json);
  }, [useProxy, apiBaseUrl, bearerToken]);

  const { items: orgs, status, error, refresh, loading } = useAsyncList({
    enabled: signedIn,
    load: loadOrgs,
  });

  async function createOrg(e: React.FormEvent) {
    e.preventDefault();
    if (!signedIn) {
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
    await refresh();
  }

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Organizations"
        description="Create or open an org, then pick it in the workspace bar for org-scoped routes."
      />

      <GuidedSection title="New organization" divided>
        <form className="flex max-w-md flex-col gap-4 sm:flex-row sm:items-end" onSubmit={(e) => void createOrg(e)}>
          <FormField label="Name" htmlFor="org-name" className="min-w-0 flex-1">
            <WbInput
              id="org-name"
              value={orgName}
              onChange={(e) => setOrgName(e.target.value)}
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
        title="Your organizations"
        actions={
          <RefreshButton loading={loading} disabled={!signedIn} onClick={() => void refresh()} />
        }
      >
        <AsyncFeedback
          canLoad={signedIn}
          gate={<SessionGate requirement="bearer" />}
          status={status}
          error={error}
          empty={
            orgs.length === 0 ? (
              <p className="text-sm text-ink-secondary">No organizations yet.</p>
            ) : undefined
          }
        />

        {orgs.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Name</th>
                <th>Namespace</th>
                <th>Id</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {orgs.map((o) => (
                <tr key={o.id}>
                  <td className="font-medium text-ink">{o.name}</td>
                  <td className="text-ink-secondary">{o.namespace || "—"}</td>
                  <td className="max-w-[12rem] truncate font-mono text-xs text-ink-muted">{o.id}</td>
                  <td className="text-right">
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
          </DataTable>
        ) : null}
      </GuidedSection>
    </div>
  );
}
