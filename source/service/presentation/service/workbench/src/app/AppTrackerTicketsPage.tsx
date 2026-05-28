import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { nameField } from "@/lib/resourceName";
import { useTrackerBroadcastChannel } from "@/lib/useTrackerBroadcastChannel";
import type { Chunk, TicketSummaryRow } from "@/app/types";
import { displayAgentic, displaySubStatus } from "@/lib/ticketStateDisplay";
import { canonicalTicketStatus } from "@/lib/ticketWorkflow";
import { useWorkbenchStore } from "@/store/workbenchStore";

function asTicketChunk(json: unknown): Chunk<TicketSummaryRow> | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) {
    return null;
  }
  const items: TicketSummaryRow[] = [];
  for (const raw of o.items) {
    if (!raw || typeof raw !== "object") {
      continue;
    }
    const t = raw as Record<string, unknown>;
    if (typeof t.id === "string" && typeof t.name === "string") {
      const status = typeof t.status === "string" ? t.status : "";
      items.push({
        id: t.id,
        name: t.name,
        status,
        subStatus: typeof t.subStatus === "string" ? t.subStatus : status,
        agentic:
          typeof t.agentic === "string"
            ? t.agentic
            : t.agentic === null
              ? null
              : undefined,
        priority: typeof t.priority === "number" ? t.priority : 0,
      });
    }
  }
  return {
    offset: typeof o.offset === "number" ? o.offset : 0,
    limit: typeof o.limit === "number" ? o.limit : items.length,
    total: typeof o.total === "number" ? o.total : items.length,
    items,
  };
}

export function AppTrackerTicketsPage() {
  const { projectId = "", trackerId = "" } = useParams();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  const [chunk, setChunk] = useState<Chunk<TicketSummaryRow> | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [ticketName, setTicketName] = useState("");
  const [ticketDescription, setTicketDescription] = useState("");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const [crumbProjectName, setCrumbProjectName] = useState<string | null>(null);
  const [crumbTrackerName, setCrumbTrackerName] = useState<string | null>(null);

  const loadTickets = useCallback(
    async (opts?: { quiet?: boolean }) => {
      const quiet = opts?.quiet === true;
      if (!quiet) {
        setLoading(true);
      }
      setError(null);
      if (!bearerToken.trim() || !organizationId.trim()) {
        setError("Sign in and set organization id first.");
        if (!quiet) {
          setLoading(false);
        }
        return;
      }
      if (!trackerId.trim()) {
        setError("Missing tracker id.");
        if (!quiet) {
          setLoading(false);
        }
        return;
      }
      const path = `/v1/ticket-trackers/${encodeURIComponent(trackerId)}/tickets?limit=100`;
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setChunk(null);
      } else {
        setChunk(asTicketChunk(res.json));
      }
      if (!quiet) {
        setLoading(false);
      }
    },
    [trackerId, useProxy, apiBaseUrl, bearerToken, organizationId],
  );

  useEffect(() => {
    void loadTickets();
  }, [loadTickets]);

  useTrackerBroadcastChannel({
    trackerId,
    accessToken: bearerToken,
    enabled: Boolean(bearerToken.trim() && organizationId.trim() && trackerId.trim()),
    onBroadcast: () => {
      void loadTickets({ quiet: true });
    },
  });

  useEffect(() => {
    let cancelled = false;
    if (!projectId.trim() || !trackerId.trim() || !bearerToken.trim() || !organizationId.trim()) {
      setCrumbProjectName(null);
      setCrumbTrackerName(null);
      return;
    }
    void (async () => {
      const [pRes, tRes] = await Promise.all([
        apiFetch({
          useProxy,
          apiBaseUrl,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(projectId)}`,
          bearerToken,
          organizationId,
          withOrgHeader: true,
        }),
        apiFetch({
          useProxy,
          apiBaseUrl,
          method: "GET",
          path: `/v1/ticket-trackers/${encodeURIComponent(trackerId)}`,
          bearerToken,
          organizationId,
          withOrgHeader: true,
        }),
      ]);
      if (cancelled) {
        return;
      }
      setCrumbProjectName(pRes.ok ? nameField(pRes.json) : null);
      setCrumbTrackerName(tRes.ok ? nameField(tRes.json) : null);
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId, trackerId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  async function createTicket(e: React.FormEvent) {
    e.preventDefault();
    if (!bearerToken.trim() || !organizationId.trim()) {
      setCreateMsg("Sign in and set organization id first (Account + Workspace).");
      return;
    }
    const name = ticketName.trim();
    const description = ticketDescription.trim();
    if (!name || !description) {
      setCreateMsg("Name and description are required.");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const path = `/v1/ticket-trackers/${encodeURIComponent(trackerId)}/tickets`;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { name, description },
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
    const newId = typeof body.id === "string" ? body.id : "";
    setCreateMsg(`Created ticket “${name}”${newId ? ` (id: ${newId})` : ""}.`);
    setTicketName("");
    setTicketDescription("");
    await loadTickets({ quiet: true });
  }

  const base = `/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(trackerId)}`;

  return (
    <div className="space-y-6">
      <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-ink-secondary">
        <Link to="/app/projects" className="shrink-0 font-medium text-primary hover:underline">
          Projects
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>
          /
        </span>
        <Link
          to={`/app/projects/${encodeURIComponent(projectId)}`}
          className="min-w-0 max-w-[min(14rem,42vw)] truncate font-medium text-primary hover:underline"
          title={crumbProjectName ?? undefined}
        >
          {crumbProjectName ?? "Project"}
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>
          /
        </span>
        <span
          className="min-w-0 max-w-[min(18rem,52vw)] truncate font-medium text-ink-secondary"
          title={crumbTrackerName ? `Tracker · ${crumbTrackerName}` : trackerId}
          aria-current="page"
        >
          {crumbTrackerName ? `Tracker · ${crumbTrackerName}` : "Tracker"}
        </span>
      </nav>

      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">Tickets</h1>
        <p className="mt-1 font-mono text-xs text-ink-muted">{trackerId}</p>
      </div>

      <section className="wb-callout wb-callout-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">New ticket</h4>
        <p className="mt-1 text-xs text-ink-secondary">
          Creates a ticket via{" "}
          <code className="rounded bg-panel px-1 py-0.5 text-[11px] text-ink-secondary">
            POST /v1/ticket-trackers/&#123;id&#125;/tickets
          </code>
          .
        </p>
        <form className="mt-3 space-y-3" onSubmit={createTicket}>
          <div>
            <label className="block text-xs font-medium text-ink-secondary" htmlFor="wb-ticket-name">
              Name
            </label>
            <input
              id="wb-ticket-name"
              className="mt-1 w-full max-w-md rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={ticketName}
              onChange={(e) => setTicketName(e.target.value)}
              placeholder="Short title"
              autoComplete="off"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-ink-secondary" htmlFor="wb-ticket-desc">
              Description
            </label>
            <textarea
              id="wb-ticket-desc"
              className="mt-1 w-full max-w-lg rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              rows={3}
              value={ticketDescription}
              onChange={(e) => setTicketDescription(e.target.value)}
              placeholder="What needs to be done (required by the API)"
            />
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={createBusy}
              className="rounded-md bg-primary px-3 py-2 text-sm font-medium text-white shadow-sm hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
            >
              {createBusy ? "Creating…" : "Create ticket"}
            </button>
            {createMsg ? <span className="text-sm text-ink-secondary">{createMsg}</span> : null}
          </div>
        </form>
      </section>

      {loading ? <p className="text-sm text-ink-secondary">Loading…</p> : null}
      {error ? (
        <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">
          {error}
        </div>
      ) : null}

      {!loading && !error && chunk && (
        <div className="wb-card overflow-hidden">
          <table className="min-w-full text-left text-sm">
            <thead className="bg-surface text-xs font-semibold uppercase text-ink-secondary">
              <tr>
                <th className="px-4 py-2">Name</th>
                <th className="px-4 py-2">Status</th>
                <th className="px-4 py-2">Sub-status</th>
                <th className="px-4 py-2">Agentic</th>
                <th className="px-4 py-2">Priority</th>
                <th className="px-4 py-2" />
              </tr>
            </thead>
            <tbody className="divide-y divide-mint-200">
              {chunk.items.map((row) => (
                <tr key={row.id}>
                  <td className="px-4 py-2 font-medium text-ink">{row.name}</td>
                  <td className="px-4 py-2">
                    <span className="rounded bg-mint-200/90 px-1.5 py-0.5 text-[11px] font-semibold tabular-nums text-mint-900">
                      {canonicalTicketStatus(row.status)}
                    </span>
                  </td>
                  <td className="px-4 py-2 text-ink-secondary">
                    {displaySubStatus(row.status, row.subStatus)}
                  </td>
                  <td className="px-4 py-2 text-ink-secondary">{displayAgentic(row.agentic)}</td>
                  <td className="px-4 py-2 text-ink-secondary">{row.priority}</td>
                  <td className="px-4 py-2 text-right">
                    <Link
                      to={`${base}/tickets/${encodeURIComponent(row.id)}`}
                      className="font-medium text-primary hover:underline"
                    >
                      Open
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="border-t border-mint-200 px-4 py-2 text-xs text-ink-muted">
            Showing {chunk.items.length} of {chunk.total}
          </p>
        </div>
      )}
    </div>
  );
}
