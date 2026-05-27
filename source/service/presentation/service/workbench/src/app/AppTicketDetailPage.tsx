import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { nameField } from "@/lib/resourceName";
import {
  BROADCAST_KIND_TICKET_STATUS_CHANGED,
  type TicketStatusChangedBroadcastData,
} from "@/lib/broadcastEvents";
import { useTicketBroadcastChannel } from "@/lib/useTicketBroadcastChannel";
import { useTrackerBroadcastChannel } from "@/lib/useTrackerBroadcastChannel";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import { canonicalTicketStatus, statusSelectOptions } from "@/lib/ticketWorkflow";
import { AGENTS } from "@/lib/agents";
import type { TicketDetail } from "@/app/types";
import { TicketDiscussionSection } from "@/app/TicketDiscussionSection";
import { TicketJobBroadcastPanel } from "@/app/TicketJobBroadcastPanel";
import { TicketRelationsSection } from "@/app/TicketRelationsSection";
import {
  BROADCAST_KIND_TICKET_JOB_FINISHED,
  type BroadcastTicketJobEnvelopeData,
} from "@/lib/broadcastEvents";
import {
  isTicketJobBroadcastKind,
  useTicketJobBroadcastFeed,
} from "@/lib/useTicketJobBroadcastFeed";
import { useWorkbenchStore } from "@/store/workbenchStore";

function isTicketDetail(json: unknown): json is TicketDetail {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  return typeof o.id === "string" && typeof o.name === "string" && typeof o.status === "string";
}

export function AppTicketDetailPage() {
  const { projectId = "", trackerId = "", ticketId = "" } = useParams();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  const [ticket, setTicket] = useState<TicketDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [newName, setNewName] = useState("");
  const [transitionStatus, setTransitionStatus] = useState("");
  const [assigneeDraft, setAssigneeDraft] = useState("");
  const [actionMsg, setActionMsg] = useState<string | null>(null);
  const [patchBusy, setPatchBusy] = useState(false);
  const [transBusy, setTransBusy] = useState(false);
  const [assigneeBusy, setAssigneeBusy] = useState(false);

  const [descEditing, setDescEditing] = useState(false);
  const [descriptionDraft, setDescriptionDraft] = useState("");
  const [descriptionTab, setDescriptionTab] = useState<"raw" | "preview">("raw");
  const [descPatchBusy, setDescPatchBusy] = useState(false);

  const [crumbProjectName, setCrumbProjectName] = useState<string | null>(null);
  const [crumbTrackerName, setCrumbTrackerName] = useState<string | null>(null);

  const loadTicket = useCallback(
    async (opts?: { quiet?: boolean }) => {
      const quiet = opts?.quiet === true;
      if (!quiet) {
        setDescEditing(false);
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
      const path = `/v1/tickets/${encodeURIComponent(ticketId)}`;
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
        setTicket(null);
        if (!quiet) {
          setLoading(false);
        }
        return;
      }
      if (!isTicketDetail(res.json)) {
        setError("Unexpected ticket response.");
        if (!quiet) {
          setLoading(false);
        }
        return;
      }
      setTicket(res.json);
      setNewName(res.json.name);
      setTransitionStatus(canonicalTicketStatus(res.json.status));
      setAssigneeDraft(res.json.assignedAgentId ?? "");
      if (!quiet) {
        setLoading(false);
      }
    },
    [ticketId, useProxy, apiBaseUrl, bearerToken, organizationId],
  );

  useEffect(() => {
    void loadTicket();
  }, [loadTicket]);

  const broadcastEnabled = Boolean(bearerToken.trim() && organizationId.trim() && trackerId.trim());
  const { entries: jobBroadcastEntries, runningJob, ingest: ingestJobBroadcast, clear: clearJobBroadcast } =
    useTicketJobBroadcastFeed();

  useTrackerBroadcastChannel({
    trackerId,
    accessToken: bearerToken,
    enabled: broadcastEnabled,
    onBroadcast: (_kind, data) => {
      const id =
        "ticketId" in data ? data.ticketId : "ticket_id" in data ? data.ticket_id : undefined;
      if (id === ticketId) {
        void loadTicket({ quiet: true });
      }
    },
  });

  useTicketBroadcastChannel({
    ticketId,
    accessToken: bearerToken,
    enabled: broadcastEnabled && Boolean(ticketId.trim()),
    onBroadcast: (kind, data, broadcastId) => {
      if (isTicketJobBroadcastKind(kind)) {
        const jobData = data as BroadcastTicketJobEnvelopeData;
        if (ingestJobBroadcast(kind, jobData, broadcastId)) {
          if (kind === BROADCAST_KIND_TICKET_JOB_FINISHED) {
            void loadTicket({ quiet: true });
          }
        }
        return;
      }
      if (kind === BROADCAST_KIND_TICKET_STATUS_CHANGED) {
        const statusData = data as TicketStatusChangedBroadcastData;
        setTicket((prev) =>
          prev
            ? {
                ...prev,
                status: statusData.status,
                assignedAgentId: statusData.assigned_agent_id ?? undefined,
              }
            : prev,
        );
        setTransitionStatus(canonicalTicketStatus(statusData.status));
        setAssigneeDraft(statusData.assigned_agent_id ?? "");
        return;
      }
      void loadTicket({ quiet: true });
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

  async function saveTitle() {
    const trimmed = newName.trim();
    if (!ticket || !trimmed || trimmed === ticket.name) {
      return;
    }
    setPatchBusy(true);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { name: trimmed },
    });
    setPatchBusy(false);
    if (!res.ok) {
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const refresh = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (refresh.ok && isTicketDetail(refresh.json)) {
      setTicket(refresh.json);
      setNewName(refresh.json.name);
      setTransitionStatus(canonicalTicketStatus(refresh.json.status));
      setAssigneeDraft(refresh.json.assignedAgentId ?? "");
    }
    setActionMsg("Title saved.");
  }

  async function applyTransition() {
    if (!ticket || !transitionStatus.trim()) {
      return;
    }
    if (canonicalTicketStatus(ticket.status) === transitionStatus.trim()) {
      return;
    }
    setTransBusy(true);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}/transition`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { status: transitionStatus.trim() },
    });
    setTransBusy(false);
    if (!res.ok) {
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const path = `/v1/tickets/${encodeURIComponent(ticketId)}`;
    const refresh = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (refresh.ok && isTicketDetail(refresh.json)) {
      setTicket(refresh.json);
      setNewName(refresh.json.name);
      setTransitionStatus(canonicalTicketStatus(refresh.json.status));
      setAssigneeDraft(refresh.json.assignedAgentId ?? "");
    }
    setActionMsg("Transition applied.");
  }

  async function applyAssignee() {
    if (!ticket) {
      return;
    }
    const next = assigneeDraft.trim();
    const current = ticket.assignedAgentId ?? "";
    if (next === current) {
      return;
    }
    setAssigneeBusy(true);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { assignedAgentId: next },
    });
    setAssigneeBusy(false);
    if (!res.ok) {
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const refresh = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (refresh.ok && isTicketDetail(refresh.json)) {
      setTicket(refresh.json);
      setNewName(refresh.json.name);
      setTransitionStatus(canonicalTicketStatus(refresh.json.status));
      setAssigneeDraft(refresh.json.assignedAgentId ?? "");
    }
    setActionMsg(next ? "Assignee updated." : "Assignee cleared.");
  }

  const descriptionDirty =
    descriptionDraft !== (ticket?.description ?? "");

  const readDescriptionHtml = useMemo(
    () => markdownToSafeHtml(ticket?.description ?? ""),
    [ticket?.description],
  );

  function openDescriptionEditor() {
    if (!ticket) {
      return;
    }
    setDescEditing(true);
    setDescriptionDraft(ticket.description ?? "");
    setDescriptionTab("raw");
    setActionMsg(null);
  }

  function cancelDescriptionEdit() {
    setDescEditing(false);
    setDescriptionDraft("");
    setDescriptionTab("raw");
  }

  async function saveDescription() {
    if (!ticket || !descriptionDirty) {
      return;
    }
    setDescPatchBusy(true);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { description: descriptionDraft },
    });
    setDescPatchBusy(false);
    if (!res.ok) {
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const refresh = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (refresh.ok && isTicketDetail(refresh.json)) {
      setTicket(refresh.json);
      setNewName(refresh.json.name);
      setTransitionStatus(canonicalTicketStatus(refresh.json.status));
      setAssigneeDraft(refresh.json.assignedAgentId ?? "");
    }
    setDescEditing(false);
    setDescriptionDraft("");
    setActionMsg("Description updated.");
  }

  const trackerHref = `/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(trackerId)}`;

  if (loading) {
    return <p className="text-sm text-ink-secondary">Loading ticket…</p>;
  }
  if (error) {
    return (
      <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">
        {error}
      </div>
    );
  }
  if (!ticket) {
    return null;
  }

  const nameDirty = newName.trim() !== "" && newName.trim() !== ticket.name;
  const transitionDirty =
    transitionStatus.trim() !== "" &&
    canonicalTicketStatus(ticket.status) !== transitionStatus.trim();
  const assigneeDirty = assigneeDraft.trim() !== (ticket.assignedAgentId ?? "");

  return (
    <div className="w-full space-y-8">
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
        <Link
          to={trackerHref}
          className="min-w-0 max-w-[min(16rem,48vw)] truncate font-medium text-primary hover:underline"
          title={
            crumbTrackerName ? `Tracker · ${crumbTrackerName}` : "Ticket tracker"
          }
        >
          {crumbTrackerName ? `Tracker · ${crumbTrackerName}` : "Tracker"}
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>
          /
        </span>
        <span
          className="min-w-0 max-w-[min(18rem,52vw)] truncate font-medium text-ink-secondary"
          title={ticket.name}
          aria-current="page"
        >
          {ticket.name}
        </span>
      </nav>

      <article className="wb-card overflow-hidden">
        {actionMsg ? (
          <p
            className="border-b border-border/50 bg-mint-50/90 px-6 py-3 text-sm text-mint-900 sm:px-8"
            role="status"
          >
            {actionMsg}
          </p>
        ) : null}

        <div className="p-6 sm:p-8">
          <div className="flex flex-col gap-6 lg:flex-row lg:items-start lg:justify-between lg:gap-8">
            <div className="min-w-0 flex-1 space-y-3">
              <div>
                <label htmlFor="ticket-title" className="sr-only">
                  Ticket title
                </label>
                <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:gap-3">
                  <input
                    id="ticket-title"
                    type="text"
                    value={newName}
                    onChange={(e) => setNewName(e.target.value)}
                    className="min-w-0 flex-1 border-b-2 border-transparent bg-transparent pb-1 text-2xl font-semibold leading-tight text-ink placeholder:text-ink-muted focus:border-primary focus:outline-none"
                    placeholder="Ticket title"
                    autoComplete="off"
                  />
                  {nameDirty ? (
                <button
                  type="button"
                  disabled={patchBusy}
                  onClick={() => void saveTitle()}
                  className="shrink-0 rounded-lg bg-primary px-4 py-1.5 text-sm font-medium text-white shadow-sm hover:bg-primary-hover disabled:opacity-50"
                >
                      {patchBusy ? "Saving…" : "Save title"}
                    </button>
                  ) : null}
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-muted">
                  <code className="rounded-md bg-surface-secondary px-2 py-0.5 font-mono text-[11px] text-ink-secondary">
                    {ticket.id}
                  </code>
                  <span>
                    Priority <span className="font-medium text-ink-secondary">{ticket.priority}</span>
                  </span>
                  {ticket.createdAt ? (
                    <span title={ticket.createdAt}>
                      Created{" "}
                      <span className="font-medium text-ink-secondary">
                        {new Date(ticket.createdAt).toLocaleString()}
                      </span>
                    </span>
                  ) : null}
                  {ticket.updatedAt ? (
                    <span title={ticket.updatedAt}>
                      Updated{" "}
                      <span className="font-medium text-ink-secondary">
                        {new Date(ticket.updatedAt).toLocaleString()}
                      </span>
                    </span>
                  ) : null}
                  {ticket.confidence != null ? (
                    <span>
                      Confidence{" "}
                      <span className="font-medium text-ink-secondary">{ticket.confidence}</span>
                    </span>
                  ) : null}
                  {ticket.complexity ? (
                    <span>
                      Complexity{" "}
                      <span className="font-medium text-ink-secondary">{ticket.complexity}</span>
                    </span>
                  ) : null}
                  {ticket.dueDate ? (
                    <span title={ticket.dueDate}>
                      Due{" "}
                      <span className="font-medium text-ink-secondary">
                        {new Date(ticket.dueDate).toLocaleDateString()}
                      </span>
                    </span>
                  ) : null}
                </div>
              </div>
            </div>

            <aside className="w-full shrink-0 rounded-xl border border-border/50 bg-surface-secondary/60 px-4 py-3 lg:w-auto lg:max-w-none lg:self-start">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                <span className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">
                  Status
                </span>
                <span
                  className="rounded bg-mint-200/90 px-1.5 py-0.5 text-[11px] font-semibold tabular-nums text-mint-900"
                  title="Current status"
                >
                  {canonicalTicketStatus(ticket.status)}
                </span>
              </div>
              <div className="mt-2 flex flex-wrap items-stretch gap-2">
                <label htmlFor="ticket-status" className="sr-only">
                  Move ticket to status
                </label>
                <select
                  id="ticket-status"
                  className="wb-input min-w-[6.5rem] flex-1 py-1.5 text-xs sm:min-w-[7.5rem] sm:flex-none"
                  value={transitionStatus}
                  onChange={(e) => setTransitionStatus(e.target.value)}
                  aria-label="Target status"
                >
                  {statusSelectOptions(canonicalTicketStatus(ticket.status)).map((s) => (
                    <option key={s} value={s}>
                      {s}
                    </option>
                  ))}
                </select>
                <button
                  type="button"
                  disabled={transBusy || !transitionDirty}
                  onClick={() => void applyTransition()}
                  className="shrink-0 rounded bg-mint-900 px-2.5 py-1 text-xs font-medium text-white hover:bg-mint-800 disabled:cursor-not-allowed disabled:opacity-40"
                >
                  {transBusy ? "…" : "Apply"}
                </button>
              </div>

              <div className="mt-3 border-t border-border/40 pt-3">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">
                    Assignee
                  </span>
                  <span
                    className="rounded bg-mint-200/90 px-1.5 py-0.5 text-[11px] font-semibold text-mint-900"
                    title={ticket.assignedAgentId ?? undefined}
                  >
                    {ticket.assignedAgentId
                      ? AGENTS.find((a) => a.id === ticket.assignedAgentId)?.name ?? "Unknown agent"
                      : "Unassigned"}
                  </span>
                </div>
                <div className="mt-2 flex flex-wrap items-stretch gap-2">
                  <label htmlFor="ticket-assignee" className="sr-only">
                    Assign ticket to agent
                  </label>
                  <select
                    id="ticket-assignee"
                    className="wb-input min-w-[6.5rem] flex-1 py-1.5 text-xs sm:min-w-[7.5rem] sm:flex-none"
                    value={assigneeDraft}
                    onChange={(e) => setAssigneeDraft(e.target.value)}
                    aria-label="Target assignee"
                  >
                    <option value="">Unassigned</option>
                    {AGENTS.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.name}
                      </option>
                    ))}
                  </select>
                  <button
                    type="button"
                    disabled={assigneeBusy || !assigneeDirty}
                    onClick={() => void applyAssignee()}
                    className="shrink-0 rounded bg-mint-900 px-2.5 py-1 text-xs font-medium text-white hover:bg-mint-800 disabled:cursor-not-allowed disabled:opacity-40"
                  >
                    {assigneeBusy ? "…" : "Apply"}
                  </button>
                </div>
              </div>
            </aside>
          </div>
        </div>

        <div className="border-t border-border/50 bg-mint-50/25 p-6 sm:p-8">
          <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="text-sm font-semibold text-ink-secondary">Description</h2>
            <p className="text-xs text-ink-muted">
              Markdown · preview sanitized (
              <abbr title="HTML is parsed then cleaned with DOMPurify">safe</abbr>)
            </p>
          </div>

          {!descEditing ? (
            <button
              type="button"
              onClick={openDescriptionEditor}
              className="group w-full rounded-xl border border-dashed border-border/70 bg-panel/80 px-4 py-4 text-left shadow-sm transition hover:border-primary/50 hover:bg-mint-50/50"
            >
              {(ticket.description ?? "").trim() ? (
                <div
                  className="ticket-md-preview"
                  dangerouslySetInnerHTML={{ __html: readDescriptionHtml }}
                />
              ) : (
                <span className="text-sm text-ink-muted">
                  Add a description (Markdown). Click to edit…
                </span>
              )}
            </button>
          ) : (
            <div className="space-y-3">
              <div className="flex gap-1 border-b border-border/50">
                <button
                  type="button"
                  onClick={() => setDescriptionTab("raw")}
                  className={
                    descriptionTab === "raw"
                      ? "border-b-2 border-primary px-3 py-2 text-sm font-medium text-ink"
                      : "px-3 py-2 text-sm font-medium text-ink-muted hover:text-ink-secondary"
                  }
                >
                  Raw
                </button>
                <button
                  type="button"
                  onClick={() => setDescriptionTab("preview")}
                  className={
                    descriptionTab === "preview"
                      ? "border-b-2 border-primary px-3 py-2 text-sm font-medium text-ink"
                      : "px-3 py-2 text-sm font-medium text-ink-muted hover:text-ink-secondary"
                  }
                >
                  Preview
                </button>
              </div>

              {descriptionTab === "raw" ? (
                <textarea
                  id="ticket-description-raw"
                  className="wb-input min-h-[16rem] w-full resize-y font-mono text-sm"
                  value={descriptionDraft}
                  onChange={(e) => setDescriptionDraft(e.target.value)}
                  spellCheck={false}
                  aria-label="Ticket description (Markdown)"
                />
              ) : (
                <div
                  className="ticket-md-preview wb-input min-h-[16rem]"
                  dangerouslySetInnerHTML={{
                    __html: markdownToSafeHtml(descriptionDraft),
                  }}
                />
              )}

              <div className="flex flex-wrap items-center gap-2">
                {descriptionDirty ? (
                  <button
                    type="button"
                    disabled={descPatchBusy}
                    onClick={() => void saveDescription()}
                    className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white shadow-sm hover:bg-primary-hover disabled:opacity-50"
                  >
                    {descPatchBusy ? "Saving…" : "Save description"}
                  </button>
                ) : null}
                <button
                  type="button"
                  disabled={descPatchBusy}
                  onClick={cancelDescriptionEdit}
                  className="rounded-lg border border-border bg-panel px-4 py-2 text-sm font-medium text-ink-secondary shadow-sm hover:bg-surface-secondary disabled:opacity-50"
                >
                  Cancel
                </button>
              </div>
            </div>
          )}
        </div>
      </article>

      <TicketJobBroadcastPanel
        entries={jobBroadcastEntries}
        runningJob={runningJob}
        onClear={clearJobBroadcast}
      />

      <TicketRelationsSection
        ticketId={ticketId}
        trackerId={trackerId}
        useProxy={useProxy}
        apiBaseUrl={apiBaseUrl}
        bearerToken={bearerToken}
        organizationId={organizationId}
      />

      <TicketDiscussionSection
        ticketId={ticketId}
        useProxy={useProxy}
        apiBaseUrl={apiBaseUrl}
        bearerToken={bearerToken}
        organizationId={organizationId}
      />
    </div>
  );
}
