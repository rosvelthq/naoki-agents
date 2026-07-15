import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { nameField } from "@/lib/resourceName";
import {
  BROADCAST_KIND_TICKET_STATUS_CHANGED,
  type TicketStatusChangedBroadcastData,
} from "@/lib/broadcastEvents";
import { useTicketBroadcastChannel } from "@/lib/useTicketBroadcastChannel";
import { useTrackerBroadcastChannel } from "@/lib/useTrackerBroadcastChannel";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import { TicketStateBadge } from "@/components/TicketStateBadge";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { canonicalTicketStatus, statusSelectOptions } from "@/lib/ticketWorkflow";
import { agentNameById } from "@/lib/agents";
import { useOrgAgents } from "@/lib/useOrgAgents";
import type { ProjectMemberRow, TicketDetail } from "@/app/types";
import { TicketDiscussionSection } from "@/app/TicketDiscussionSection";
import { TicketEventsSection } from "@/app/TicketEventsSection";
import { TicketEnvironmentsSection } from "@/app/TicketEnvironmentsSection";
import { TicketRuntimeVarsSection } from "@/app/TicketRuntimeVarsSection";
import { TicketJobBroadcastPanel } from "@/app/TicketJobBroadcastPanel";
import { TicketRelationsSection } from "@/app/TicketRelationsSection";
import { WbSelect, WbTextarea } from "@/components/workbench/FormField";
import { WbButton } from "@/components/workbench/WbButton";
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

function parseProjectMembers(json: unknown): ProjectMemberRow[] {
  const raw = (json as { members?: unknown } | null)?.members;
  if (!Array.isArray(raw)) {
    return [];
  }
  return raw
    .map((r) => (r ?? {}) as Record<string, unknown>)
    .filter((r) => typeof r.accountId === "string")
    .map((r) => ({
      id: typeof r.id === "string" ? r.id : "",
      projectId: typeof r.projectId === "string" ? r.projectId : "",
      accountId: r.accountId as string,
      roleId: typeof r.roleId === "string" ? r.roleId : "",
    }));
}

function memberLabel(accountId: string): string {
  return accountId.length > 8 ? `${accountId.slice(0, 8)}…` : accountId;
}

function accountIdsFromMembersResponse(json: unknown): string[] {
  const raw = (json as { accountIds?: unknown } | null)?.accountIds;
  if (!Array.isArray(raw)) {
    return [];
  }
  return raw.filter((x): x is string => typeof x === "string");
}

export function AppTicketDetailPage() {
  const { projectId = "", trackerId = "", ticketId = "" } = useParams();
  const { agents } = useOrgAgents();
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
  const [publishBusy, setPublishBusy] = useState(false);
  const [assigneeBusy, setAssigneeBusy] = useState(false);

  const [projectMembers, setProjectMembers] = useState<ProjectMemberRow[]>([]);
  const [memberDraft, setMemberDraft] = useState("");
  const [memberBusy, setMemberBusy] = useState(false);

  const [descEditing, setDescEditing] = useState(false);
  const [descriptionDraft, setDescriptionDraft] = useState("");
  const [descriptionTab, setDescriptionTab] = useState<"raw" | "preview">("raw");
  const [descPatchBusy, setDescPatchBusy] = useState(false);

  const [crumbProjectName, setCrumbProjectName] = useState<string | null>(null);
  const [crumbTrackerName, setCrumbTrackerName] = useState<string | null>(null);
  const titleRef = useRef<HTMLTextAreaElement>(null);

  const resizeTitleField = useCallback(() => {
    const el = titleRef.current;
    if (!el) {
      return;
    }
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  }, []);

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

  useLayoutEffect(() => {
    resizeTitleField();
  }, [newName, ticket?.name, loading, resizeTitleField]);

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
                subStatus: statusData.sub_status,
                agentic: statusData.agentic,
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
      const [pRes, tRes, mRes] = await Promise.all([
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
        apiFetch({
          useProxy,
          apiBaseUrl,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(projectId)}/members`,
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
      setProjectMembers(mRes.ok ? parseProjectMembers(mRes.json) : []);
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
      path:
        ticket.kind === "INTERACTIVE"
          ? `/v1/sessions/${encodeURIComponent(ticketId)}/transition`
          : `/v1/tickets/${encodeURIComponent(ticketId)}/transition`,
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

  async function applyPublish() {
    if (!ticket) {
      return;
    }
    setPublishBusy(true);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}/publish`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setPublishBusy(false);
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
    setActionMsg("Published: pull request(s) merged.");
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

  async function addMember() {
    const acct = memberDraft.trim();
    if (!ticket || !acct) {
      return;
    }
    setMemberBusy(true);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}/members`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { accountId: acct },
    });
    setMemberBusy(false);
    if (!res.ok) {
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const ids = accountIdsFromMembersResponse(res.json);
    setTicket((prev) => (prev ? { ...prev, assignedMemberIds: ids } : prev));
    setMemberDraft("");
    setActionMsg("Person assigned.");
  }

  async function removeMember(accountId: string) {
    if (!ticket) {
      return;
    }
    setMemberBusy(true);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}/members/${encodeURIComponent(accountId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setMemberBusy(false);
    if (!res.ok) {
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const ids = accountIdsFromMembersResponse(res.json);
    setTicket((prev) => (prev ? { ...prev, assignedMemberIds: ids } : prev));
    setActionMsg("Person unassigned.");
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
    return <p className="text-sm text-red-800">{error}</p>;
  }
  if (!ticket) {
    return null;
  }

  const nameDirty = newName.trim() !== "" && newName.trim() !== ticket.name;
  const transitionDirty =
    transitionStatus.trim() !== "" &&
    canonicalTicketStatus(ticket.status) !== transitionStatus.trim();
  const assigneeDirty = assigneeDraft.trim() !== (ticket.assignedAgentId ?? "");

  const trackerLabel = crumbTrackerName ? `Tracker · ${crumbTrackerName}` : "Tracker";

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Projects", to: "/app/projects" },
          {
            label: crumbProjectName ?? "Project",
            to: `/app/projects/${encodeURIComponent(projectId)}`,
            title: crumbProjectName ?? undefined,
          },
          { label: trackerLabel, to: trackerHref, title: crumbTrackerName ?? undefined },
          { label: ticket.name, current: true, title: ticket.name },
        ]}
      />

      {actionMsg ? <p className="text-sm text-ink-secondary" role="status">{actionMsg}</p> : null}

      <div className="flex flex-col gap-6 lg:flex-row lg:items-start lg:justify-between">
        <div className="min-w-0 flex-1 space-y-3">
          <div>
            <label htmlFor="ticket-title" className="sr-only">
              Ticket title
            </label>
            <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:gap-3">
              <textarea
                ref={titleRef}
                id="ticket-title"
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                onInput={resizeTitleField}
                rows={1}
                className="min-w-0 flex-1 resize-none overflow-hidden border-b border-transparent bg-transparent pb-1 text-2xl font-semibold leading-tight wrap-break-word text-ink placeholder:text-ink-muted focus:border-primary focus:outline-none"
                placeholder="Ticket title"
                autoComplete="off"
              />
              {nameDirty ? (
                <WbButton
                  type="button"
                  disabled={patchBusy}
                  onClick={() => void saveTitle()}
                  variant="primary"
                  className="shrink-0"
                >
                  {patchBusy ? "Saving…" : "Save title"}
                </WbButton>
              ) : null}
            </div>
            <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-muted">
              <code className="font-mono text-[11px] text-ink-secondary">{ticket.id}</code>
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

        <div className="w-full shrink-0 space-y-3 lg:w-64">
          <TicketStateBadge
            layout="stack"
            status={ticket.status}
            subStatus={ticket.subStatus}
            agentic={ticket.agentic}
          />
          <div className="flex flex-wrap items-stretch gap-2">
            <label htmlFor="ticket-status" className="sr-only">
              Move ticket to status
            </label>
            <WbSelect
              id="ticket-status"
              className="min-w-[6.5rem] flex-1 text-xs"
              value={transitionStatus}
              onChange={(e) => setTransitionStatus(e.target.value)}
              aria-label="Target status"
            >
              {statusSelectOptions(canonicalTicketStatus(ticket.status), ticket.kind).map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </WbSelect>
            <WbButton
              type="button"
              disabled={transBusy || !transitionDirty}
              onClick={() => void applyTransition()}
              size="sm"
              className="shrink-0"
            >
              {transBusy ? "…" : "Apply"}
            </WbButton>
          </div>
          {canonicalTicketStatus(ticket.status) === "IN_REVIEW" ? (
            <WbButton
              type="button"
              disabled={publishBusy}
              onClick={() => void applyPublish()}
              size="sm"
              className="w-full"
              title="Squash-merge the ticket's pull request(s) and move it to Done"
            >
              {publishBusy ? "Publishing…" : "Publish (merge PR)"}
            </WbButton>
          ) : null}
          <div className="space-y-2 border-t border-mint-200 pt-3">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">
                Assignee
              </span>
              <span
                className="rounded bg-mint-200/90 px-1.5 py-0.5 text-[11px] font-semibold text-mint-900"
                title={ticket.assignedAgentId ?? undefined}
              >
                {ticket.assignedAgentId
                  ? agentNameById(ticket.assignedAgentId, agents) === ticket.assignedAgentId
                    ? "Unknown agent"
                    : agentNameById(ticket.assignedAgentId, agents)
                  : "Unassigned"}
              </span>
            </div>
            <div className="flex flex-wrap items-stretch gap-2">
              <label htmlFor="ticket-assignee" className="sr-only">
                Assign ticket to agent
              </label>
              <WbSelect
                id="ticket-assignee"
                className="min-w-[6.5rem] flex-1 text-xs"
                value={assigneeDraft}
                onChange={(e) => setAssigneeDraft(e.target.value)}
                aria-label="Target assignee"
              >
                <option value="">Unassigned</option>
                {agents.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                  </option>
                ))}
              </WbSelect>
              <WbButton
                type="button"
                disabled={assigneeBusy || !assigneeDirty}
                onClick={() => void applyAssignee()}
                size="sm"
                className="shrink-0"
              >
                {assigneeBusy ? "…" : "Apply"}
              </WbButton>
            </div>
          </div>
          <div className="space-y-2 border-t border-mint-200 pt-3">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">
                People
              </span>
              {(ticket.assignedMemberIds ?? []).length === 0 ? (
                <span className="text-[11px] text-ink-muted">No people assigned</span>
              ) : (
                (ticket.assignedMemberIds ?? []).map((accountId) => (
                  <span
                    key={accountId}
                    className="inline-flex items-center gap-1 rounded bg-mint-200/90 px-1.5 py-0.5 text-[11px] font-semibold text-mint-900"
                    title={accountId}
                  >
                    {memberLabel(accountId)}
                    <button
                      type="button"
                      aria-label={`Unassign ${accountId}`}
                      disabled={memberBusy}
                      onClick={() => void removeMember(accountId)}
                      className="text-mint-900/70 hover:text-mint-900 disabled:opacity-50"
                    >
                      ×
                    </button>
                  </span>
                ))
              )}
            </div>
            <div className="flex flex-wrap items-stretch gap-2">
              <label htmlFor="ticket-member" className="sr-only">
                Assign ticket to a person
              </label>
              <WbSelect
                id="ticket-member"
                className="min-w-[6.5rem] flex-1 text-xs"
                value={memberDraft}
                onChange={(e) => setMemberDraft(e.target.value)}
                aria-label="Person to assign"
              >
                <option value="">Select person…</option>
                {projectMembers
                  .filter((m) => !(ticket.assignedMemberIds ?? []).includes(m.accountId))
                  .map((m) => (
                    <option key={m.accountId} value={m.accountId}>
                      {memberLabel(m.accountId)}
                    </option>
                  ))}
              </WbSelect>
              <WbButton
                type="button"
                disabled={memberBusy || !memberDraft.trim()}
                onClick={() => void addMember()}
                size="sm"
                className="shrink-0"
              >
                {memberBusy ? "…" : "Add"}
              </WbButton>
            </div>
          </div>
        </div>
      </div>

      <GuidedSection
        title="Description"
        description="Markdown · preview sanitized (safe HTML via DOMPurify)"
        divided
      >
        {!descEditing ? (
          <button
            type="button"
            onClick={openDescriptionEditor}
            className="group w-full rounded-lg border border-dashed border-border/70 px-4 py-4 text-left transition hover:border-primary/50 hover:bg-mint-50/30"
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
              <WbTextarea
                id="ticket-description-raw"
                className="min-h-[16rem] resize-y font-mono text-sm"
                value={descriptionDraft}
                onChange={(e) => setDescriptionDraft(e.target.value)}
                spellCheck={false}
                aria-label="Ticket description (Markdown)"
              />
            ) : (
              <div
                className="ticket-md-preview min-h-[16rem] rounded-lg border border-input bg-background px-2.5 py-2"
                dangerouslySetInnerHTML={{
                  __html: markdownToSafeHtml(descriptionDraft),
                }}
              />
            )}

            <div className="flex flex-wrap items-center gap-2">
              {descriptionDirty ? (
                <WbButton
                  type="button"
                  disabled={descPatchBusy}
                  onClick={() => void saveDescription()}
                  variant="primary"
                >
                  {descPatchBusy ? "Saving…" : "Save description"}
                </WbButton>
              ) : null}
              <WbButton type="button" disabled={descPatchBusy} onClick={cancelDescriptionEdit}>
                Cancel
              </WbButton>
            </div>
          </div>
        )}
      </GuidedSection>

      <TicketJobBroadcastPanel
        entries={jobBroadcastEntries}
        runningJob={runningJob}
        onClear={clearJobBroadcast}
      />

      <TicketEnvironmentsSection
        ticketId={ticketId}
        useProxy={useProxy}
        apiBaseUrl={apiBaseUrl}
        bearerToken={bearerToken}
        organizationId={organizationId}
      />

      <TicketRuntimeVarsSection
        ticketId={ticketId}
        projectId={projectId}
        initialValueTarget={ticket.activeValueTarget}
        initialRunMode={ticket.activeRunMode}
        useProxy={useProxy}
        apiBaseUrl={apiBaseUrl}
        bearerToken={bearerToken}
        organizationId={organizationId}
      />

      <TicketEventsSection
        ticketId={ticketId}
        useProxy={useProxy}
        apiBaseUrl={apiBaseUrl}
        bearerToken={bearerToken}
        organizationId={organizationId}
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
