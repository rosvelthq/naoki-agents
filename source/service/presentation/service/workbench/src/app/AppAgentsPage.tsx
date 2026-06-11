import { useCallback, useState } from "react";
import { Link } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput, WbSelect } from "@/components/workbench/FormField";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { StatusBadge } from "@/components/workbench/SearchSelectField";
import { WbButton } from "@/components/workbench/WbButton";
import { AGENT_STATUSES } from "@/app/types";
import { parseAgents } from "@/lib/catalogParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

export function AppAgentsPage() {
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();

  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [status, setStatus] = useState<string>("ACTIVE");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const canLoad = signedIn && orgReady;

  const loadAgents = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/agents",
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseAgents(res.json);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items: agents, status: listStatus, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadAgents,
  });

  async function createAgent(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) {
      setCreateMsg("Sign in and pick an organization.");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/agents",
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: {
        name: name.trim(),
        description: description.trim(),
        status,
      },
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    setCreateMsg(`Created agent "${name.trim()}".`);
    setName("");
    setDescription("");
    setStatus("ACTIVE");
    await refresh();
  }

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Agents"
        description="Organization agents available for ticket assignment and directive matching."
      />

      <GuidedSection title="New agent" divided>
        <form className="grid max-w-2xl gap-4" onSubmit={(e) => void createAgent(e)}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Name" htmlFor="agent-name">
              <WbInput
                id="agent-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
            </FormField>
            <FormField label="Status" htmlFor="agent-status">
              <WbSelect
                id="agent-status"
                value={status}
                onChange={(e) => setStatus(e.target.value)}
              >
                {AGENT_STATUSES.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </WbSelect>
            </FormField>
          </div>
          <FormField label="Description" htmlFor="agent-description">
            <WbInput
              id="agent-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </FormField>
          <WbButton type="submit" disabled={createBusy} variant="primary" className="w-fit">
            {createBusy ? "Creating…" : "Create agent"}
          </WbButton>
        </form>
        {createMsg ? (
          <p className="text-sm text-ink-secondary" role="status">
            {createMsg}
          </p>
        ) : null}
      </GuidedSection>

      <GuidedSection
        title="Agents"
        actions={
          <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
        }
      >
        <AsyncFeedback
          canLoad={canLoad}
          gate={<SessionGate requirement="org" />}
          status={listStatus}
          error={error}
          empty={
            agents.length === 0 ? (
              <p className="text-sm text-ink-secondary">No agents yet.</p>
            ) : undefined
          }
        />

        {agents.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Name</th>
                <th>Status</th>
                <th>Description</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {agents.map((a) => (
                <tr key={a.id}>
                  <td className="font-medium text-ink">{a.name}</td>
                  <td>
                    <StatusBadge status={a.status} />
                  </td>
                  <td className="max-w-xs truncate text-ink-secondary">{a.description || "—"}</td>
                  <td className="text-right">
                    <Link
                      to={`/app/agents/${encodeURIComponent(a.id)}`}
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
