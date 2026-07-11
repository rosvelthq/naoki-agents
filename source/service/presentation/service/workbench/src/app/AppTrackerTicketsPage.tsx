import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput, WbTextarea } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { TicketKanbanBoard } from "@/components/workbench/TicketKanbanBoard";
import { WorkbenchResourceId } from "@/components/workbench/WorkbenchResourceId";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import { nameField } from "@/lib/resourceName";
import { useTrackerBroadcastChannel } from "@/lib/useTrackerBroadcastChannel";
import type { Chunk, TicketSummaryRow } from "@/app/types";
import { displayAgentic, displaySubStatus } from "@/lib/ticketStateDisplay";
import { canonicalTicketStatus, canTransitionTicket } from "@/lib/ticketWorkflow";

const TICKET_VIEW_STORAGE_KEY = "presentation-service-workbench-ticket-view";

type TicketListView = "list" | "board";

function readStoredTicketView(): TicketListView {
  try {
    const stored = localStorage.getItem(TICKET_VIEW_STORAGE_KEY);
    if (stored === "list" || stored === "board") {
      return stored;
    }
  } catch {
    /* ignore */
  }
  return "list";
}

function persistTicketView(view: TicketListView) {
  try {
    localStorage.setItem(TICKET_VIEW_STORAGE_KEY, view);
  } catch {
    /* ignore */
  }
}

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
        kind: typeof t.kind === "string" ? t.kind : undefined,
        status,
        subStatus: typeof t.subStatus === "string" ? t.subStatus : status,
        agentic:
          typeof t.agentic === "string"
            ? t.agentic
            : t.agentic === null
              ? null
              : undefined,
        priority: typeof t.priority === "number" ? t.priority : 0,
        confidence: typeof t.confidence === "number" ? t.confidence : t.confidence === null ? null : undefined,
        complexity: typeof t.complexity === "string" ? t.complexity : t.complexity === null ? null : undefined,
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
  const navigate = useNavigate();
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } = useWorkbenchSession();

  const [ticketName, setTicketName] = useState("");
  const [ticketDescription, setTicketDescription] = useState("");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const [crumbProjectName, setCrumbProjectName] = useState<string | null>(null);
  const [crumbTrackerName, setCrumbTrackerName] = useState<string | null>(null);
  const [total, setTotal] = useState(0);
  const [view, setView] = useState<TicketListView>(() => readStoredTicketView());
  const [boardMsg, setBoardMsg] = useState<string | null>(null);
  const [pendingTransitions, setPendingTransitions] = useState<Set<string>>(() => new Set());

  const pendingTicketIds = useMemo(() => pendingTransitions, [pendingTransitions]);

  function selectView(next: TicketListView) {
    setView(next);
    persistTicketView(next);
  }

  const canLoad = signedIn && orgReady && Boolean(trackerId.trim());

  const loadTickets = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/ticket-trackers/${encodeURIComponent(trackerId)}/tickets?limit=100`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    const chunk = asTicketChunk(res.json);
    if (!chunk) {
      throw new Error("Unexpected ticket list response.");
    }
    setTotal(chunk.total);
    return chunk.items;
  }, [trackerId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items: tickets, setItems, status, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadTickets,
  });

  const transitionTicket = useCallback(
    async (ticketId: string, targetStatus: string) => {
      const ticket = tickets.find((row) => row.id === ticketId);
      if (!ticket) {
        return;
      }
      const from = canonicalTicketStatus(ticket.status);
      const to = canonicalTicketStatus(targetStatus);
      if (!canTransitionTicket(from, to, ticket.kind)) {
        setBoardMsg(`Cannot move from ${from} to ${to}.`);
        return;
      }

      const snapshot = tickets;
      setBoardMsg(null);
      setItems((prev) =>
        prev.map((row) =>
          row.id === ticketId ? { ...row, status: to, subStatus: to } : row,
        ),
      );
      setPendingTransitions((prev) => new Set(prev).add(ticketId));

      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "POST",
        path:
          ticket.kind === "INTERACTIVE"
            ? `/v1/sessions/${encodeURIComponent(ticketId)}/transition`
            : `/v1/tickets/${encodeURIComponent(ticketId)}/transition`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
        body: { status: to },
      });

      setPendingTransitions((prev) => {
        const next = new Set(prev);
        next.delete(ticketId);
        return next;
      });

      if (!res.ok) {
        setItems(snapshot);
        setBoardMsg(apiErrorMessage(res));
        return;
      }
    },
    [tickets, setItems, useProxy, apiBaseUrl, bearerToken, organizationId],
  );

  useTrackerBroadcastChannel({
    trackerId,
    accessToken: bearerToken,
    enabled: canLoad,
    onBroadcast: () => {
      void refresh();
    },
  });

  useEffect(() => {
    let cancelled = false;
    if (!projectId.trim() || !trackerId.trim() || !canLoad) {
      setCrumbProjectName(null);
      setCrumbTrackerName(null);
      return;
    }
    void (async () => {
      const [projectRes, trackerRes] = await Promise.all([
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
      if (cancelled) return;
      setCrumbProjectName(projectRes.ok ? nameField(projectRes.json) : null);
      setCrumbTrackerName(trackerRes.ok ? nameField(trackerRes.json) : null);
    })();
    return () => {
      cancelled = true;
    };
  }, [projectId, trackerId, useProxy, apiBaseUrl, bearerToken, organizationId, canLoad]);

  async function createSession() {
    if (!canLoad) {
      setCreateMsg("Sign in and set organization id first.");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/projects/${encodeURIComponent(projectId)}/sessions`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: {},
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
    const newId = typeof body.id === "string" ? body.id : "";
    setCreateMsg(`Created session${newId ? ` (id: ${newId})` : ""}.`);
    await refresh();
    if (newId) {
      navigate(
        `/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(trackerId)}/sessions/${encodeURIComponent(newId)}`,
      );
    }
  }

  async function createTicket(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) {
      setCreateMsg("Sign in and set organization id first.");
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
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/ticket-trackers/${encodeURIComponent(trackerId)}/tickets`,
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
    await refresh();
  }

  const base = `/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(trackerId)}`;
  const trackerLabel = crumbTrackerName ? `Tracker · ${crumbTrackerName}` : "Tracker";

  const listGate = !signedIn ? (
    <SessionGate requirement="bearer" />
  ) : !orgReady ? (
    <SessionGate requirement="org" />
  ) : null;

  return (
    <div className="wb-stack-sm">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div className="min-w-0 space-y-1.5">
          <GuidedBreadcrumb
            items={[
              { label: "Projects", to: "/app/projects" },
              {
                label: crumbProjectName ?? "Project",
                to: `/app/projects/${encodeURIComponent(projectId)}`,
                title: crumbProjectName ?? undefined,
              },
              { label: trackerLabel, current: true, title: crumbTrackerName ?? trackerId },
            ]}
          />
          <WorkbenchResourceId
            method="GET"
            segments={[
              { text: "/v1/ticket-trackers/" },
              { text: trackerId, copyLabel: "Tracker ID" },
              { text: "/tickets" },
            ]}
          />
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-2">
          <div className="wb-view-toggle" role="group" aria-label="Ticket view">
            <button
              type="button"
              className="wb-view-toggle-btn"
              data-active={view === "list"}
              aria-pressed={view === "list"}
              onClick={() => selectView("list")}
            >
              List
            </button>
            <button
              type="button"
              className="wb-view-toggle-btn"
              data-active={view === "board"}
              aria-pressed={view === "board"}
              onClick={() => selectView("board")}
            >
              Board
            </button>
          </div>
          <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
          <WbButton type="button" disabled={createBusy || !canLoad} variant="primary" onClick={() => void createSession()}>
            {createBusy ? "Creating…" : "New session"}
          </WbButton>
        </div>
      </div>

      <GuidedSection>
        <AsyncFeedback
          canLoad={canLoad}
          gate={listGate}
          status={status}
          error={error}
          empty={
            tickets.length === 0 ? (
              <p className="text-sm text-ink-secondary">No tickets yet.</p>
            ) : undefined
          }
        />

        {tickets.length > 0 ? (
          <>
            {view === "board" ? (
              <>
                <TicketKanbanBoard
                  tickets={tickets}
                  ticketBasePath={base}
                  pendingTicketIds={pendingTicketIds}
                  onTransition={transitionTicket}
                />
                {boardMsg ? (
                  <p className="text-sm text-error" role="status">
                    {boardMsg}
                  </p>
                ) : null}
              </>
            ) : (
              <DataTable>
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Status</th>
                    <th>Sub-status</th>
                    <th>Agentic</th>
                    <th>Priority</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {tickets.map((row) => (
                    <tr key={row.id}>
                      <td className="font-medium text-ink">{row.name}</td>
                      <td>
                        <span className="rounded bg-mint-200/90 px-1.5 py-0.5 text-[11px] font-semibold tabular-nums text-mint-900">
                          {canonicalTicketStatus(row.status)}
                        </span>
                      </td>
                      <td className="text-ink-secondary">
                        {displaySubStatus(row.status, row.subStatus)}
                      </td>
                      <td className="text-ink-secondary">{displayAgentic(row.agentic)}</td>
                      <td className="text-ink-secondary">{row.priority}</td>
                      <td className="text-right">
                        <Link
                          to={`${base}/${row.kind === "INTERACTIVE" ? "sessions" : "tickets"}/${encodeURIComponent(row.id)}`}
                          className="text-sm font-medium text-primary hover:underline"
                        >
                          Open →
                        </Link>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </DataTable>
            )}
            <p className="text-xs text-ink-muted">
              Showing {tickets.length} of {total}
            </p>
          </>
        ) : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>New ticket</summary>
        <form className="mt-4 max-w-lg space-y-4" onSubmit={(e) => void createTicket(e)}>
          <FormField label="Name" htmlFor="wb-ticket-name">
            <WbInput
              id="wb-ticket-name"
              value={ticketName}
              onChange={(e) => setTicketName(e.target.value)}
              placeholder="Short title"
              autoComplete="off"
            />
          </FormField>
          <FormField label="Description" htmlFor="wb-ticket-desc">
            <WbTextarea
              id="wb-ticket-desc"
              rows={3}
              value={ticketDescription}
              onChange={(e) => setTicketDescription(e.target.value)}
              placeholder="What needs to be done (required by the API)"
            />
          </FormField>
          <div className="flex flex-wrap items-center gap-3">
            <WbButton type="submit" disabled={createBusy} variant="primary">
              {createBusy ? "Creating…" : "Create ticket"}
            </WbButton>
            {createMsg ? <span className="text-sm text-ink-secondary">{createMsg}</span> : null}
          </div>
        </form>
      </details>
    </div>
  );
}
